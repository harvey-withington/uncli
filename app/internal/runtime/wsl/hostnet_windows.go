package wsl

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// hostsFile is Windows' hosts file.
func hostsFile() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "drivers", "etc", "hosts")
}

// windowsRoots is the authorities Windows trusts (the current user's and
// the machine's Root stores) as PEM, each once, in a steady order so an
// unchanged set is seen as unchanged. A store that can't be opened is
// skipped.
func windowsRoots() ([]byte, error) {
	store, err := windows.UTF16PtrFromString("ROOT")
	if err != nil {
		return nil, err
	}
	found := map[[32]byte][]byte{}
	for _, where := range []uint32{windows.CERT_SYSTEM_STORE_CURRENT_USER, windows.CERT_SYSTEM_STORE_LOCAL_MACHINE} {
		h, err := windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM, 0, 0, where|windows.CERT_STORE_READONLY_FLAG, uintptr(unsafe.Pointer(store)))
		if err != nil {
			continue
		}
		var c *windows.CertContext
		for {
			if c, err = windows.CertEnumCertificatesInStore(h, c); err != nil || c == nil {
				break
			}
			der := bytes.Clone(unsafe.Slice(c.EncodedCert, c.Length))
			if _, err := x509.ParseCertificate(der); err != nil {
				continue
			}
			found[sha256.Sum256(der)] = der
		}
		_ = windows.CertCloseStore(h, 0)
	}
	var out bytes.Buffer
	for _, k := range slices.SortedFunc(maps.Keys(found), func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) }) {
		_ = pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: found[k]})
	}
	return out.Bytes(), nil
}
