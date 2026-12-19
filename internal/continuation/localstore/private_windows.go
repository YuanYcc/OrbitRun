// SPDX-License-Identifier: AGPL-3.0-only
package localstore

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func privateWindowsAttributes(directory bool) (windows.SecurityAttributes, error) {
	var attrs windows.SecurityAttributes
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return attrs, err
	}
	if user == nil || user.User.Sid == nil {
		return attrs, os.ErrPermission
	}
	sid := user.User.Sid.String()
	flags := ""
	if directory {
		flags = "OICI"
	}
	ace := "(A;" + flags + ";FA;;;"
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P" + ace + sid + ")" + ace + "SY)" + ace + "BA)")
	if err != nil {
		return attrs, err
	}
	attrs.SecurityDescriptor = sd
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	return attrs, nil
}

// MkdirPrivate assigns a protected DACL at creation, without changing existing data.
func MkdirPrivate(path string) error {
	attrs, err := privateWindowsAttributes(true)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	err = windows.CreateDirectory(p, &attrs)
	runtime.KeepAlive(attrs)
	return err
}

func createPrivateFile(_ *os.Root, path, _ string) error {
	return CreatePrivateFile(path)
}

// CreatePrivateFile creates only a new file, with an explicit user owner and ACL.
func CreatePrivateFile(path string) error {
	attrs, err := privateWindowsAttributes(false)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, &attrs,
		windows.CREATE_NEW, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	runtime.KeepAlive(attrs)
	if err != nil {
		return err
	}
	return windows.CloseHandle(h)
}

func relayPrivate(path string, _ os.FileInfo, directory bool) bool {
	// On Windows permissions 0600 are not an access-control boundary. Require an
	// existing private DACL as well as ownership; never repair permissions silently.
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return false
	}
	administrators, e := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if e != nil {
		return false
	}
	system, e := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if e != nil {
		return false
	}
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return false
	}
	owner, _, e := sd.Owner()
	if e != nil || owner == nil || !owner.Equals(user.User.Sid) {
		return false
	}
	dacl, _, e := sd.DACL()
	if e != nil || dacl == nil || dacl.AceCount == 0 {
		return false
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(dacl, i, &ace) != nil || ace == nil {
			return false
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			// A basic allow ACE contains a SID directly after its mask. Windows
			// validated the security descriptor before returning the buffer.
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if !sid.Equals(user.User.Sid) && !sid.Equals(administrators) && !sid.Equals(system) {
				return false
			}
		default:
			return false // Unknown/callback/object ACEs are not interpreted.
		}
	}
	attrPath, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return false
	}
	attr, e := windows.GetFileAttributes(attrPath)
	if e != nil || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	if directory {
		return true
	}
	h, e := windows.CreateFile(attrPath, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(h, &info) == nil && info.NumberOfLinks == 1 && info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}
