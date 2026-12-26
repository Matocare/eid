//go:build cgo

package pcsc

// #cgo LDFLAGS: -framework PCSC
// #include <stdlib.h>
// #include <string.h>
// #include <PCSC/winscard.h>
// #include <PCSC/wintypes.h>
//
// // The structure has no padding on macOS, which Go cannot express, so C fills it.
// static int32_t reader_state(SCARDCONTEXT service, const char *name, uint32_t *event) {
//     SCARD_READERSTATE_A state;
//     memset(&state, 0, sizeof state);
//     state.szReader = name;
//     int32_t r = SCardGetStatusChange(service, 0, &state, 1);
//     *event = state.dwEventState;
//     return r;
// }
import "C"

import (
	"bytes"
	"unsafe"
)

type handle int32

func establish() (handle, error) {
	var service C.SCARDCONTEXT
	r := C.SCardEstablishContext(scopeSystem, nil, nil, &service)
	return handle(service), check(uint32(r))
}

func release(service handle) { C.SCardReleaseContext(C.SCARDCONTEXT(service)) }

func listReaders(service handle) ([]string, error) {
	var size C.uint32_t
	r := C.SCardListReaders(C.SCARDCONTEXT(service), nil, nil, &size)
	if err := check(uint32(r)); err != nil {
		return nil, err
	}
	names := make([]byte, int(size)+1)
	r = C.SCardListReaders(C.SCARDCONTEXT(service), nil, (*C.char)(unsafe.Pointer(&names[0])), &size)
	if err := check(uint32(r)); err != nil {
		return nil, err
	}
	// Each name ends with a zero, and an empty name ends the list.
	var list []string
	for name := range bytes.SplitSeq(names, []byte{0}) {
		if len(name) == 0 {
			break
		}
		list = append(list, string(name))
	}
	return list, nil
}

func readerState(service handle, reader string) (uint32, error) {
	name := C.CString(reader)
	defer C.free(unsafe.Pointer(name))
	var event C.uint32_t
	r := C.reader_state(C.SCARDCONTEXT(service), name, &event)
	return uint32(event), check(uint32(r))
}

func connect(service handle, reader string, share, protocols uint32) (handle, uint32, error) {
	name := C.CString(reader)
	defer C.free(unsafe.Pointer(name))
	var card C.SCARDHANDLE
	var protocol C.uint32_t
	r := C.SCardConnect(C.SCARDCONTEXT(service), name, C.uint32_t(share), C.uint32_t(protocols), &card, &protocol)
	return handle(card), uint32(protocol), check(uint32(r))
}

func reconnect(card handle, protocols, how uint32) (uint32, error) {
	var protocol C.uint32_t
	r := C.SCardReconnect(C.SCARDHANDLE(card), shareShared, C.uint32_t(protocols), C.uint32_t(how), &protocol)
	return uint32(protocol), check(uint32(r))
}

func disconnect(card handle, how uint32) { C.SCardDisconnect(C.SCARDHANDLE(card), C.uint32_t(how)) }

func begin(card handle) error {
	return check(uint32(C.SCardBeginTransaction(C.SCARDHANDLE(card))))
}

func end(card handle) { C.SCardEndTransaction(C.SCARDHANDLE(card), leaveCard) }

func transmit(card handle, protocol uint32, command, answer []byte) (uint32, error) {
	var header, received C.SCARD_IO_REQUEST
	header.dwProtocol = C.uint32_t(protocol)
	header.cbPciLength = C.sizeof_SCARD_IO_REQUEST
	size := C.uint32_t(len(answer))
	r := C.SCardTransmit(C.SCARDHANDLE(card), &header, (*C.uchar)(&command[0]), C.uint32_t(len(command)),
		&received, (*C.uchar)(&answer[0]), &size)
	return uint32(size), check(uint32(r))
}
