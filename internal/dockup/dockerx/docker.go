package dockerx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type Client struct {
	http *http.Client
	log  *slog.Logger
}

type ContainerInfo struct {
	ID      string
	Name    string
	Image   string
	ImageID string
	State   string
	Status  string
}

type listItem struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	ImageID string            `json:"ImageID"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Labels  map[string]string `json:"Labels"`
}

type createResp struct {
	ID       string   `json:"Id"`
	Warnings []string `json:"Warnings"`
}

func New(log *slog.Logger) (*Client, error) {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/docker.sock")
		},
	}
	return &Client{http: &http.Client{Transport: transport, Timeout: 0}, log: log}, nil
}

func (c *Client) Close() error { return nil }

// IsSelfContainer reports whether id is the container this process runs in.
// Used to route updates of the merged dockerCopilot+DockUP container through
// the self-update helper instead of stopping ourselves mid-update.
//
// The hostname check alone is not enough: Docker only defaults the hostname
// to the short container ID, and a recreate that copies the old Config (as
// UpdateContainer does) leaves a stale hostname behind, after which the
// process no longer recognises itself and would stop its own container.
// So also look for our own container ID in /proc/self/mountinfo and
// /proc/self/cgroup, which name it regardless of the hostname.
func IsSelfContainer(id string) bool {
	id = normalizeContainerID(id)
	if id == "" {
		return false
	}
	if hostname, err := os.Hostname(); err == nil {
		if h := normalizeContainerID(hostname); h != "" && strings.HasPrefix(id, h) {
			return true
		}
	}
	for _, path := range []string{"/proc/self/mountinfo", "/proc/self/cgroup"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if containerIDInProc(string(data), id) {
			return true
		}
	}
	return false
}

func normalizeContainerID(id string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "sha256:")
}

var containerIDPattern = regexp.MustCompile(`[0-9a-f]{64}`)

// containerIDInProc reports whether proc content (mountinfo or cgroup)
// mentions the given container ID. The ID appears in bind-mount sources
// such as /var/lib/docker/containers/<id>/resolv.conf and in cgroup paths
// such as /docker/<id> or docker-<id>.scope.
func containerIDInProc(content, id string) bool {
	id = normalizeContainerID(id)
	if len(id) < 12 {
		return false
	}
	for _, found := range containerIDPattern.FindAllString(strings.ToLower(content), -1) {
		if strings.HasPrefix(found, id) || strings.HasPrefix(id, found) {
			return true
		}
	}
	return false
}

// SelfPublishedPort returns the host port this container's containerPort
// (e.g. "12712/tcp") is published on, for bridge deployments that map a
// different host port. Empty when not published (host networking, where the
// container port is the host port) or when it cannot be determined.
func (c *Client) SelfPublishedPort(ctx context.Context, containerPort string) string {
	var items []listItem
	if err := c.doJSON(ctx, http.MethodGet, "/containers/json?filters="+url.QueryEscape(`{"status":["running"]}`), nil, &items); err != nil {
		return ""
	}
	for _, item := range items {
		if !IsSelfContainer(item.ID) {
			continue
		}
		var inspect struct {
			NetworkSettings struct {
				Ports map[string][]struct {
					HostPort string `json:"HostPort"`
				} `json:"Ports"`
			} `json:"NetworkSettings"`
		}
		if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(item.ID)+"/json", nil, &inspect); err != nil {
			return ""
		}
		for _, binding := range inspect.NetworkSettings.Ports[containerPort] {
			if binding.HostPort != "" {
				return binding.HostPort
			}
		}
		return ""
	}
	return ""
}

func (c *Client) RunningContainers(ctx context.Context) ([]ContainerInfo, error) {
	var items []listItem
	if err := c.doJSON(ctx, http.MethodGet, "/containers/json?filters="+url.QueryEscape(`{"status":["running"]}`), nil, &items); err != nil {
		return nil, err
	}
	out := make([]ContainerInfo, 0, len(items))
	for _, item := range items {
		out = append(out, c.containerInfoFromListItem(ctx, item))
	}
	return out, nil
}

func (c *Client) resolveContainerImageRef(ctx context.Context, id string) string {
	if id == "" {
		return ""
	}
	var inspect map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &inspect); err != nil {
		c.log.Debug("resolve container image ref failed", "container", id, "error", err)
		return ""
	}
	cfg, _ := inspect["Config"].(map[string]any)
	return strings.TrimSpace(str(cfg["Image"]))
}

// PullProgress 是镜像拉取的聚合下载进度（所有层合计）。
type PullProgress struct {
	Current int64
	Total   int64
}

// PullProgressFunc 接收拉取进度回调；调用方自行节流。
type PullProgressFunc func(PullProgress)

func (c *Client) PullImage(ctx context.Context, ref string) error {
	return c.PullImageWithProgress(ctx, ref, nil)
}

func (c *Client) PullImageWithProgress(ctx context.Context, ref string, progress PullProgressFunc) error {
	if !isPullable(ref) {
		return fmt.Errorf("image %q is not tag based, skip", ref)
	}
	path := "/images/create?fromImage=" + url.QueryEscape(ref)
	resp, err := c.do(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return consumePullStream(resp.Body, progress)
}

// consumePullStream 解析 Docker pull 的 JSON 行流，聚合各层下载进度，
// 并把流里报告的错误（如 pull access denied）返回出来。
func consumePullStream(body io.Reader, progress PullProgressFunc) error {
	type layer struct{ current, total int64 }
	layers := map[string]*layer{}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var pullErr error
	for scanner.Scan() {
		var line struct {
			Status         string `json:"status"`
			ID             string `json:"id"`
			Error          string `json:"error"`
			ProgressDetail struct {
				Current int64 `json:"current"`
				Total   int64 `json:"total"`
			} `json:"progressDetail"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			continue
		}
		if line.Error != "" {
			pullErr = fmt.Errorf("%s", line.Error)
			continue
		}
		if line.ID == "" || progress == nil {
			continue
		}
		l := layers[line.ID]
		if l == nil {
			l = &layer{}
			layers[line.ID] = l
		}
		if line.ProgressDetail.Total > 0 {
			l.total = line.ProgressDetail.Total
			l.current = line.ProgressDetail.Current
		}
		switch line.Status {
		case "Download complete", "Pull complete", "Already exists":
			if l.total > 0 {
				l.current = l.total
			}
		}
		var agg PullProgress
		for _, v := range layers {
			agg.Current += v.current
			agg.Total += v.total
		}
		if agg.Total > 0 {
			progress(agg)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return pullErr
}

func (c *Client) InspectImageID(ctx context.Context, ref string) (string, error) {
	var data map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/images/"+url.PathEscape(ref)+"/json", nil, &data); err != nil {
		return "", err
	}
	if id, _ := data["Id"].(string); id != "" {
		return id, nil
	}
	if id, _ := data["ID"].(string); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("image id not found for %s", ref)
}

func (c *Client) UpdateContainer(ctx context.Context, id string, imageRef string, cleanup bool) (oldID, newID string, err error) {
	return c.UpdateContainerWithProgress(ctx, id, imageRef, cleanup, nil)
}

func (c *Client) UpdateContainerWithProgress(ctx context.Context, id string, imageRef string, cleanup bool, progress PullProgressFunc) (oldID, newID string, err error) {
	if imageRef != "" {
		if err := c.PullImageWithProgress(ctx, imageRef, progress); err != nil {
			return "", "", fmt.Errorf("pull target image %s: %w", imageRef, err)
		}
		if _, err := c.InspectImageID(ctx, imageRef); err != nil {
			return "", "", fmt.Errorf("inspect target image %s: %w", imageRef, err)
		}
	}

	var inspect map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &inspect); err != nil {
		return "", "", err
	}
	oldID = str(inspect["Id"])
	oldName := strings.TrimPrefix(str(inspect["Name"]), "/")
	oldImageID := str(inspect["Image"])

	cfg, _ := inspect["Config"].(map[string]any)
	body := map[string]any{}
	for k, v := range cfg {
		body[k] = v
	}
	if imageRef != "" {
		body["Image"] = imageRef
	}
	// A hostname equal to the old short container ID is Docker's default,
	// not a user choice: drop it so the new container gets its own ID as
	// hostname instead of a stale one.
	if h := normalizeContainerID(str(body["Hostname"])); h != "" && strings.HasPrefix(normalizeContainerID(oldID), h) {
		delete(body, "Hostname")
	}
	hostCfg, _ := inspect["HostConfig"].(map[string]any)
	body["HostConfig"] = hostCfg
	// Endpoint config conflicts with host/none/container network modes
	// (dockerCopilot is typically deployed with --network host), so only
	// carry it over for ordinary bridge-style networks.
	switch mode := str(hostCfg["NetworkMode"]); {
	case mode == "host" || mode == "none" || strings.HasPrefix(mode, "container:"):
	default:
		body["NetworkingConfig"] = buildNetworkingConfig(inspect["NetworkSettings"])
	}

	if err := c.postEmpty(ctx, "/containers/"+url.PathEscape(oldID)+"/stop?t=30"); err != nil {
		return oldID, "", fmt.Errorf("stop container %s: %w", oldName, err)
	}

	backupName := fmt.Sprintf("%s-dockup-backup-%d", oldName, time.Now().Unix())
	if err := c.postEmpty(ctx, "/containers/"+url.PathEscape(oldID)+"/rename?name="+url.QueryEscape(backupName)); err != nil {
		_ = c.postEmpty(ctx, "/containers/"+url.PathEscape(oldID)+"/start")
		return oldID, "", fmt.Errorf("rename old container: %w", err)
	}

	rollback := func(removeNewID string) {
		rbCtx, rbCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer rbCancel()
		if removeNewID != "" {
			if err := c.delete(rbCtx, "/containers/"+url.PathEscape(removeNewID)+"?force=true"); err != nil {
				c.log.Warn("rollback failed to remove new container", "container", removeNewID, "error", err)
			}
		}
		if err := c.postEmpty(rbCtx, "/containers/"+url.PathEscape(oldID)+"/rename?name="+url.QueryEscape(oldName)); err != nil {
			c.log.Warn("rollback failed to rename backup container", "container", backupName, "error", err)
		}
		if err := c.postEmpty(rbCtx, "/containers/"+url.PathEscape(oldID)+"/start"); err != nil {
			c.log.Error("rollback failed to restart old container", "container", oldName, "error", err)
		}
	}

	var created createResp
	if err := c.doJSON(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(oldName), body, &created); err != nil {
		rollback("")
		return oldID, "", fmt.Errorf("create new container: %w", err)
	}
	newID = created.ID

	if err := c.postEmpty(ctx, "/containers/"+url.PathEscape(newID)+"/start"); err != nil {
		rollback(newID)
		return oldID, newID, fmt.Errorf("start new container failed, rolled back: %w", err)
	}

	if err := c.waitHealthy(ctx, newID, 5*time.Minute); err != nil {
		rollback(newID)
		return oldID, newID, fmt.Errorf("healthcheck failed, rolled back: %w", err)
	}

	if err := c.delete(ctx, "/containers/"+url.PathEscape(oldID)+"?force=true"); err != nil {
		c.log.Warn("failed to remove backup container", "container", backupName, "error", err)
	}
	if cleanup && oldImageID != "" {
		c.cleanupImage(oldImageID)
	}
	return oldID, newID, nil
}

// cleanupImage removes the old image synchronously. It must not run in a
// goroutine: in the self-update helper the process exits as soon as
// UpdateContainer returns, which killed the async delete before it ran
// and left the old image dangling.
func (c *Client) cleanupImage(imageID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := c.delete(ctx, "/images/"+url.PathEscape(imageID)+"?force=false&noprune=false"); err != nil {
		c.log.Warn("failed to remove old image", "image", imageID, "error", err)
	}
}

func (c *Client) RunSelfUpdateHelper(ctx context.Context, helperImage, targetID, targetImage string, cleanup bool) (string, error) {
	if helperImage == "" || targetID == "" || targetImage == "" {
		return "", fmt.Errorf("helperImage, targetID and targetImage are required")
	}
	name := fmt.Sprintf("dockup-self-update-%d", time.Now().Unix())
	body := map[string]any{
		"Image": helperImage,
		"Env": []string{
			"DOCKUP_APPLY_CONTAINER_ID=" + targetID,
			"DOCKUP_APPLY_IMAGE_REF=" + targetImage,
			fmt.Sprintf("CLEANUP=%t", cleanup),
		},
		"HostConfig": map[string]any{
			"Binds":       []string{"/var/run/docker.sock:/var/run/docker.sock"},
			"AutoRemove":  true,
			"NetworkMode": "none",
		},
	}
	var created createResp
	if err := c.doJSON(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), body, &created); err != nil {
		return "", err
	}
	if err := c.postEmpty(ctx, "/containers/"+url.PathEscape(created.ID)+"/start"); err != nil {
		_ = c.delete(ctx, "/containers/"+url.PathEscape(created.ID)+"?force=true")
		return "", err
	}
	return created.ID, nil
}

func (c *Client) waitHealthy(ctx context.Context, id string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		var inspect map[string]any
		if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &inspect); err != nil {
			return err
		}
		state, _ := inspect["State"].(map[string]any)
		if running, _ := state["Running"].(bool); !running {
			return fmt.Errorf("container exited")
		}
		health, _ := state["Health"].(map[string]any)
		if health == nil {
			return nil
		}
		switch str(health["Status"]) {
		case "healthy":
			return nil
		case "unhealthy":
			return fmt.Errorf("container unhealthy")
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("healthcheck timeout")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func buildNetworkingConfig(v any) map[string]any {
	settings, _ := v.(map[string]any)
	nets, _ := settings["Networks"].(map[string]any)
	endpoints := map[string]any{}
	for name, raw := range nets {
		ep, _ := raw.(map[string]any)
		copy := map[string]any{}
		for k, val := range ep {
			copy[k] = val
		}
		for _, k := range []string{"NetworkID", "EndpointID", "Gateway", "IPAddress", "IPPrefixLen", "IPv6Gateway", "GlobalIPv6Address", "GlobalIPv6PrefixLen", "MacAddress"} {
			delete(copy, k)
		}
		endpoints[name] = copy
	}
	return map[string]any{"EndpointsConfig": endpoints}
}

func (c *Client) postEmpty(ctx context.Context, path string) error {
	resp, err := c.do(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (c *Client) delete(ctx context.Context, path string) error {
	resp, err := c.do(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	resp, err := c.do(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == http.StatusNotModified {
		return resp, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return nil, fmt.Errorf("docker API %s %s failed: %s %s", method, path, resp.Status, strings.TrimSpace(string(b)))
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func isPullable(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "sha256:") || strings.Contains(ref, "@sha256:") {
		return false
	}
	return true
}
