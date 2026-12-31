package dockerx

import "testing"

func TestContainerIDInProc(t *testing.T) {
	id := "bfc5c4068933aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	mountinfo := "1234 1230 8:1 /var/lib/docker/containers/" + id + "/resolv.conf /etc/resolv.conf rw - ext4 /dev/sda1 rw\n"
	if !containerIDInProc(mountinfo, id) {
		t.Fatal("mountinfo should match own container id")
	}
	cgroup := "0::/system.slice/docker-" + id + ".scope\n"
	if !containerIDInProc(cgroup, id) {
		t.Fatal("cgroup should match own container id")
	}
	other := "10ca7805b156bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if containerIDInProc(mountinfo, other) {
		t.Fatal("must not match a different container id")
	}
	if containerIDInProc("", id) || containerIDInProc(mountinfo, "") {
		t.Fatal("empty input must not match")
	}
}
