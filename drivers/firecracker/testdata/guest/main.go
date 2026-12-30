// SPDX-License-Identifier: MPL-2.0

// Command guest is the first process of the test VMs. The word after
// "test.do=" on the kernel command line selects its work.
package main

import (
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
	"time"
)

// marker is the text that the guest writes to each drive.
const marker = "written by the guest"

func main() {
	fmt.Println("GUEST-UP")
	try("proc", os.MkdirAll("/proc", 0o755))
	try("mount proc", syscall.Mount("proc", "/proc", "proc", 0, ""))
	try("dev", os.MkdirAll("/dev", 0o755))
	try("mount dev", syscall.Mount("dev", "/dev", "devtmpfs", 0, ""))
	cmdline, err := os.ReadFile("/proc/cmdline")
	try("command line", err)
	do := ""
	for _, word := range strings.Fields(string(cmdline)) {
		if value, found := strings.CutPrefix(word, "test.do="); found {
			do = value
		}
	}

	for c := 'a'; c <= 'p'; c++ {
		if disk := "/dev/vd" + string(c); exists(disk) {
			fmt.Printf("DRIVE %s write=%t\n", disk, write(disk))
		}
	}
	links, err := net.Interfaces()
	try("interfaces", err)
	for _, l := range links {
		fmt.Printf("LINK %s\n", l.Name)
	}
	fmt.Println("GUEST-READY")
	switch do {
	case "sleep":
		time.Sleep(time.Hour)
	case "panic":
		os.Exit(3) // The end of the first process is a kernel panic.
	case "memory":
		use()
	}
	try("reboot", syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART))
}

func try(what string, err error) {
	if err != nil {
		fmt.Printf("GUEST-ERROR %s: %v\n", what, err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// write returns true when the disk accepts the marker.
func write(disk string) bool {
	f, err := os.OpenFile(disk, os.O_RDWR|os.O_SYNC, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 512)
	copy(b, marker)
	_, err = f.Write(b)
	return err == nil
}

// use writes to most of the memory of the VM.
func use() {
	var info syscall.Sysinfo_t
	try("memory", syscall.Sysinfo(&info))
	b := make([]byte, info.Freeram/10*7)
	for i := 0; i < len(b); i += os.Getpagesize() {
		b[i] = 1
	}
	fmt.Printf("MEMORY-USED %d MB\n", len(b)>>20)
}
