package module

import (
	"context"
	"strings"
	"time"

	ref "github.com/distribution/reference"
	"github.com/onlyLTY/dockerCopilot/internal/domain/updatecheck"
	"github.com/onlyLTY/dockerCopilot/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

const ContentDigestHeader = "Docker-Content-Digest"

// maxRegistryHostAttempts 是 docker.io 镜像单次检测最多尝试的源数量。
// 首选源（官方或已探测可达的加速源）失败（如加速源对未缓存镜像回 403）
// 时，其余源并发竞速、第一个成功即返回，避免串行逐个等超时，
// 也避免单个源拒绝就判定检测失败。
const maxRegistryHostAttempts = 12

func CheckImageRefUpdate(imageNameAndTag string, localRepoDigests []string) (bool, error) {
	result, err := CheckImageRefState(imageNameAndTag, localRepoDigests)
	if err != nil {
		// 私有仓库/匿名无权限/网络抖动时无法可靠检测，按“不提示更新”降级，避免刷错误日志或误报。
		return false, nil
	}
	return result.NeedUpdate, nil
}

// CheckImageRefState 检测镜像是否有更新。docker.io 镜像先查首选源，
// 失败时其余源（官方/用户加速/内置加速）并发竞速；其他 registry 只查自身。
func CheckImageRefState(imageNameAndTag string, localRepoDigests []string) (updatecheck.RegistryCheckResult, error) {
	hosts := registryHostsForImage(imageNameAndTag)
	result, err := checkImageRefViaHost(hosts[0], imageNameAndTag, localRepoDigests)
	if err == nil || len(hosts) == 1 {
		return result, err
	}
	logx.Infof("check image update for [%s] via %s failed: %v, racing %d other source(s)", imageNameAndTag, hosts[0], err, len(hosts)-1)

	type outcome struct {
		host   string
		result updatecheck.RegistryCheckResult
		err    error
	}
	results := make(chan outcome, len(hosts)-1)
	for _, host := range hosts[1:] {
		go func(host string) {
			r, e := checkImageRefViaHost(host, imageNameAndTag, localRepoDigests)
			results <- outcome{host: host, result: r, err: e}
		}(host)
	}
	lastResult, lastErr := result, err
	for range hosts[1:] {
		o := <-results
		if o.err == nil {
			logx.Infof("check image update for [%s] succeeded via %s", imageNameAndTag, o.host)
			return o.result, nil
		}
		lastResult, lastErr = o.result, o.err
	}
	return lastResult, lastErr
}

func checkImageRefViaHost(host string, imageNameAndTag string, localRepoDigests []string) (updatecheck.RegistryCheckResult, error) {
	checker := updatecheck.NewRegistryChecker()
	checker.ResolveHost = GetRegistryAddress
	if host != "" {
		checker.ManifestHost = host
	}
	checker.Token = func(ctx context.Context, imageName string) (string, error) {
		return GetTokenForHost(types.Image{ImageName: imageName}, "", host)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return checker.CheckImageRef(ctx, imageNameAndTag, localRepoDigests)
}

// registryHostsForImage 返回检测时依次尝试的 registry host。
// docker.io：首选已探测可达的源，其后是官方源、用户加速源、内置加速源；
// 其他 registry 返回单个空字符串，表示走默认解析（只查自身）。
func registryHostsForImage(imageNameAndTag string) []string {
	normalizedRef, err := ref.ParseNormalizedNamed(imageNameAndTag)
	if err != nil || ref.Domain(normalizedRef) != DefaultRegistryDomain {
		return []string{""}
	}
	return orderedDockerIOHosts(resolveDockerIOHost(), dockerIOHostCandidates(userConfiguredAccelerators()), maxRegistryHostAttempts)
}

func orderedDockerIOHosts(preferred string, candidates []string, limit int) []string {
	hosts := make([]string, 0, limit)
	seen := map[string]struct{}{}
	appendHost := func(host string) {
		host = strings.TrimSpace(host)
		if host == "" || len(hosts) >= limit {
			return
		}
		if _, ok := seen[host]; ok {
			return
		}
		seen[host] = struct{}{}
		hosts = append(hosts, host)
	}
	appendHost(preferred)
	for _, host := range candidates {
		appendHost(host)
	}
	if len(hosts) == 0 {
		return []string{DefaultRegistryHost}
	}
	return hosts
}

func compareRemoteDigestWithLocalRepoDigests(imageNameAndTag string, remoteDigest string, localRepoDigests []string) bool {
	return updatecheck.CompareRemoteDigestsForLegacy(imageNameAndTag, remoteDigest, "", localRepoDigests)
}

func BuildManifestURL(image types.Image) (string, error) {
	checker := updatecheck.NewRegistryChecker()
	checker.ResolveHost = GetRegistryAddress
	manifestURL, _, err := checker.BuildManifestURL(image.ImageName, image.ImageTag)
	return manifestURL, err
}

func GetDigest(url string, token string) (string, error) {
	checker := updatecheck.NewRegistryChecker()
	digest, _, err := checker.FetchManifest(context.Background(), url, token)
	if err != nil {
		return "", err
	}
	return digest, nil
}
