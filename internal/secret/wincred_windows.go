package secret

import (
	"fmt"
	"syscall"
	"unsafe"
)

// The Windows Credential Manager, through advapi32 (standard library only).
var (
	advapi32   = syscall.NewLazyDLL("advapi32.dll")
	procWrite  = advapi32.NewProc("CredWriteW")
	procRead   = advapi32.NewProc("CredReadW")
	procDelete = advapi32.NewProc("CredDeleteW")
	procFree   = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	errorNotFound           = syscall.Errno(1168) // ERROR_NOT_FOUND
)

// credential mirrors CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func credWrite(target, user string, blob []byte) error {
	if len(blob) == 0 {
		return fmt.Errorf("empty secret")
	}
	t, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	u, err := syscall.UTF16PtrFromString(user)
	if err != nil {
		return err
	}
	c := credential{
		Type:               credTypeGeneric,
		TargetName:         t,
		UserName:           u,
		CredentialBlobSize: uint32(len(blob)), //nolint:gosec // G115: secrets are tiny
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocalMachine,
	}
	if r, _, e := procWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 { //nolint:gosec // G103: Windows API call
		return fmt.Errorf("saving to Windows Credential Manager: %w", e)
	}
	return nil
}

func credRead(target string) ([]byte, error) {
	t, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}
	var p *credential
	if r, _, e := procRead.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&p))); r == 0 { //nolint:gosec // G103: Windows API call
		return nil, fmt.Errorf("reading from Windows Credential Manager: %w", e)
	}
	defer procFree.Call(uintptr(unsafe.Pointer(p)))                                          //nolint:errcheck,gosec // CredFree returns nothing useful; G103: Windows API call
	return append([]byte(nil), unsafe.Slice(p.CredentialBlob, p.CredentialBlobSize)...), nil //nolint:gosec // G103: copies the blob out before CredFree
}

func credDelete(target string) error {
	t, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	if r, _, e := procDelete.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0); r == 0 && e != errorNotFound { //nolint:gosec // G103: Windows API call
		return fmt.Errorf("deleting from Windows Credential Manager: %w", e)
	}
	return nil
}
