package printer

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winspool               = windows.NewLazySystemDLL("winspool.drv")
	procOpenPrinterW       = winspool.NewProc("OpenPrinterW")
	procClosePrinter       = winspool.NewProc("ClosePrinter")
	procStartDocPrinterW   = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter      = winspool.NewProc("EndDocPrinter")
	procStartPagePrinter   = winspool.NewProc("StartPagePrinter")
	procEndPagePrinter     = winspool.NewProc("EndPagePrinter")
	procWritePrinter       = winspool.NewProc("WritePrinter")
	procEnumPrintersW      = winspool.NewProc("EnumPrintersW")
	procGetDefaultPrinterW = winspool.NewProc("GetDefaultPrinterW")
)

const (
	printerEnumLocal       = 0x2
	printerEnumConnections = 0x4
)

// docInfo1 es DOC_INFO_1W.
type docInfo1 struct {
	docName    *uint16
	outputFile *uint16
	datatype   *uint16
}

// printerInfo2 es PRINTER_INFO_2W completo: 13 punteros y luego 8 DWORD.
type printerInfo2 struct {
	serverName         *uint16
	printerName        *uint16
	shareName          *uint16
	portName           *uint16
	driverName         *uint16
	comment            *uint16
	location           *uint16
	devMode            uintptr
	sepFile            *uint16
	printProcessor     *uint16
	datatype           *uint16
	parameters         *uint16
	securityDescriptor uintptr
	attributes         uint32
	priority           uint32
	defaultPriority    uint32
	startTime          uint32
	untilTime          uint32
	status             uint32
	jobs               uint32
	averagePPM         uint32
}

// printSpooler manda los bytes en crudo (RAW) a la cola de Windows, todas las copias en un
// solo documento. El nombre va en UTF-16, así que espacios, puntos, paréntesis y tildes llegan
// exactos.
func printSpooler(name string, data []byte, copies int) error {
	pName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return fmt.Errorf("nombre de impresora inválido %q", name)
	}

	var h windows.Handle
	if r, _, e := procOpenPrinterW.Call(uintptr(unsafe.Pointer(pName)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		return fmt.Errorf("no existe la impresora %q en esta PC o el servicio no tiene acceso (%v)", name, e)
	}
	defer procClosePrinter.Call(uintptr(h))

	doc := docInfo1{
		docName:  windows.StringToUTF16Ptr("print-agent"),
		datatype: windows.StringToUTF16Ptr("RAW"),
	}
	if r, _, e := procStartDocPrinterW.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&doc))); r == 0 {
		return fmt.Errorf("la impresora %q no aceptó el trabajo (%v)", name, e)
	}
	if r, _, e := procStartPagePrinter.Call(uintptr(h)); r == 0 {
		procEndDocPrinter.Call(uintptr(h))
		return fmt.Errorf("la impresora %q no aceptó el trabajo (%v)", name, e)
	}

	for i := 0; i < copies; i++ {
		if err := writePrinter(h, data); err != nil {
			procEndPagePrinter.Call(uintptr(h))
			procEndDocPrinter.Call(uintptr(h))
			return fmt.Errorf("no se pudo enviar el trabajo a %q: %w", name, err)
		}
	}

	if r, _, e := procEndPagePrinter.Call(uintptr(h)); r == 0 {
		procEndDocPrinter.Call(uintptr(h))
		return fmt.Errorf("no se pudo cerrar el trabajo en %q (%v)", name, e)
	}
	if r, _, e := procEndDocPrinter.Call(uintptr(h)); r == 0 {
		return fmt.Errorf("no se pudo cerrar el trabajo en %q (%v)", name, e)
	}

	return nil
}

func writePrinter(h windows.Handle, data []byte) error {
	for len(data) > 0 {
		var written uint32
		r, _, e := procWritePrinter.Call(uintptr(h), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&written)))
		if r == 0 {
			return e
		}
		if written == 0 {
			return errors.New("la cola de impresión no aceptó datos")
		}
		data = data[written:]
	}

	return nil
}

func listPrinters() ([]Info, error) {
	flags := uintptr(printerEnumLocal | printerEnumConnections)
	var needed, returned uint32

	r, _, e := procEnumPrintersW.Call(flags, 0, 2, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 && !errors.Is(e, windows.ERROR_INSUFFICIENT_BUFFER) {
		return nil, fmt.Errorf("no se pudo listar las impresoras: %v", e)
	}
	if needed == 0 {
		return []Info{}, nil
	}

	buf := make([]byte, needed)
	r, _, e = procEnumPrintersW.Call(flags, 0, 2, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil, fmt.Errorf("no se pudo listar las impresoras: %v", e)
	}

	def := defaultPrinter()
	list := make([]Info, 0, returned)
	if returned == 0 {
		return list, nil
	}
	for _, p := range unsafe.Slice((*printerInfo2)(unsafe.Pointer(&buf[0])), returned) {
		name := windows.UTF16PtrToString(p.printerName)
		if name == "" {
			continue
		}
		list = append(list, Info{
			Name:    name,
			Driver:  windows.UTF16PtrToString(p.driverName),
			Port:    windows.UTF16PtrToString(p.portName),
			Default: name == def,
		})
	}

	return list, nil
}

func defaultPrinter() string {
	var size uint32
	procGetDefaultPrinterW.Call(0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return ""
	}

	buf := make([]uint16, size)
	if r, _, _ := procGetDefaultPrinterW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return ""
	}

	return windows.UTF16ToString(buf)
}
