package pcsc

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/matocare/eid/internal/win"
)

type handle uintptr

var (
	winscard = win.DLL("winscard.dll")

	procEstablishContext = winscard.NewProc("SCardEstablishContext")
	procReleaseContext   = winscard.NewProc("SCardReleaseContext")
	procListReaders      = winscard.NewProc("SCardListReadersW")
	procGetStatusChange  = winscard.NewProc("SCardGetStatusChangeW")
	procConnect          = winscard.NewProc("SCardConnectW")
	procReconnect        = winscard.NewProc("SCardReconnect")
	procDisconnect       = winscard.NewProc("SCardDisconnect")
	procBeginTransaction = winscard.NewProc("SCardBeginTransaction")
	procEndTransaction   = winscard.NewProc("SCardEndTransaction")
	procTransmit         = winscard.NewProc("SCardTransmit")
)

func establish() (handle, error) {
	if err := winscard.Load(); err != nil {
		return 0, err
	}
	var service handle
	r, _, _ := procEstablishContext.Call(scopeSystem, 0, 0, uintptr(unsafe.Pointer(&service)))
	return service, check(uint32(r))
}

func release(service handle) { procReleaseContext.Call(uintptr(service)) }

func listReaders(service handle) ([]string, error) {
	var size uint32
	r, _, _ := procListReaders.Call(uintptr(service), 0, 0, uintptr(unsafe.Pointer(&size)))
	if err := check(uint32(r)); err != nil {
		return nil, err
	}
	names := make([]uint16, size+1)
	r, _, _ = procListReaders.Call(uintptr(service), 0,
		uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&size)))
	if err := check(uint32(r)); err != nil {
		return nil, err
	}
	// Each name ends with a zero, and an empty name ends the list.
	var list []string
	for start := 0; start < len(names) && names[start] != 0; {
		name := syscall.UTF16ToString(names[start:])
		list = append(list, name)
		for start < len(names) && names[start] != 0 {
			start++
		}
		start++
	}
	return list, nil
}

// systemReaderState is SCARD_READERSTATEW.
type systemReaderState struct {
	name         *uint16
	_            uintptr
	currentState uint32
	eventState   uint32
	atrSize      uint32
	atr          [36]byte
}

func readerState(service handle, reader string) (uint32, error) {
	state := &systemReaderState{name: win.Text(reader)}
	var pinned runtime.Pinner
	defer pinned.Unpin()
	pinned.Pin(state.name)
	r, _, _ := procGetStatusChange.Call(uintptr(service), 0, uintptr(unsafe.Pointer(state)), 1)
	return state.eventState, check(uint32(r))
}

func connect(service handle, reader string, share, protocols uint32) (handle, uint32, error) {
	var card handle
	var protocol uint32
	r, _, _ := procConnect.Call(uintptr(service), uintptr(unsafe.Pointer(win.Text(reader))), uintptr(share),
		uintptr(protocols), uintptr(unsafe.Pointer(&card)), uintptr(unsafe.Pointer(&protocol)))
	return card, protocol, check(uint32(r))
}

func reconnect(card handle, protocols, how uint32) (uint32, error) {
	var protocol uint32
	r, _, _ := procReconnect.Call(uintptr(card), shareShared, uintptr(protocols), uintptr(how),
		uintptr(unsafe.Pointer(&protocol)))
	return protocol, check(uint32(r))
}

func disconnect(card handle, how uint32) { procDisconnect.Call(uintptr(card), uintptr(how)) }

func begin(card handle) error {
	r, _, _ := procBeginTransaction.Call(uintptr(card))
	return check(uint32(r))
}

func end(card handle) { procEndTransaction.Call(uintptr(card), leaveCard) }

func transmit(card handle, protocol uint32, command, answer []byte) (uint32, error) {
	header := struct{ protocol, size uint32 }{protocol, 8} // SCARD_IO_REQUEST
	size := uint32(len(answer))
	r, _, _ := procTransmit.Call(uintptr(card), uintptr(unsafe.Pointer(&header)),
		uintptr(unsafe.Pointer(&command[0])), uintptr(len(command)), 0,
		uintptr(unsafe.Pointer(&answer[0])), uintptr(unsafe.Pointer(&size)))
	return size, check(uint32(r))
}
