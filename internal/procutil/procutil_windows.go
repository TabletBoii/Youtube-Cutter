package procutil

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type tree struct{ job windows.Handle }

func (c *Cmd) setup() {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	c.Cancel = func() error {
		c.mu.Lock()
		if c.tree.job != 0 {
			windows.TerminateJobObject(c.tree.job, 1)
		}
		c.mu.Unlock()
		return c.Process.Kill()
	}
}

func (c *Cmd) attach() {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err == nil {
		var proc windows.Handle
		proc, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid))
		if err == nil {
			err = windows.AssignProcessToJobObject(job, proc)
			windows.CloseHandle(proc)
		}
	}
	if err != nil {
		windows.CloseHandle(job)
		return
	}
	c.tree.job = job
}

func (c *Cmd) release() {
	if c.tree.job != 0 {
		windows.CloseHandle(c.tree.job)
		c.tree.job = 0
	}
}
