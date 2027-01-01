// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// crypt.go implements Standard Security Handler decryption for PDFs that open with an empty user
// password (ISO 32000-1 §7.6). Supported schemes are V=1/R=2 (RC4-40), V=2/R=3 (RC4 up to
// 128-bit), and V=4/R=4 (crypt filters with /CFM /V2, /AESV2, or /None, plus /Identity). Files
// with non-empty user passwords, unsupported handlers or revisions, or malformed encryption
// dictionaries are refused with an error.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"errors"
	"fmt"
)

// cryptMethod identifies how a stream's raw bytes are decrypted.
type cryptMethod int

const (
	cryptIdentity cryptMethod = iota
	cryptRC4
	cryptAES128
)

// cryptSpec describes the valid key-length bounds and crypt-filter mode for one (/V, /R) pair.
type cryptSpec struct {
	defaultBits int
	minBits     int
	maxBits     int
	useCF       bool
}

// standardSpecs lists every supported (/V, /R) pair for /Filter /Standard (ISO 32000-1 Table 20).
var standardSpecs = map[[2]int]cryptSpec{
	{1, 2}: {defaultBits: 40, minBits: 40, maxBits: 40, useCF: false},
	{2, 3}: {defaultBits: 40, minBits: 40, maxBits: 128, useCF: false},
	{4, 4}: {defaultBits: 128, minBits: 40, maxBits: 128, useCF: true},
}

// cfmMethods maps a V=4 crypt filter /CFM name to its decryption method (ISO 32000-1 Table 25).
var cfmMethods = map[Name]cryptMethod{
	"None":  cryptIdentity,
	"V2":    cryptRC4,
	"AESV2": cryptAES128,
}

// passwordPad is the fixed 32-byte padding string of ISO 32000-1 §7.6.3.3 Algorithm 2.
var passwordPad = [32]byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41,
	0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80,
	0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

// cryptState holds the derived file encryption key and stream decryption settings for a document.
type cryptState struct {
	key       []byte
	stmMethod cryptMethod
	cf        map[Name]cryptMethod
}

// initCrypt parses d.trailer["Encrypt"], authenticates password against the Standard Security
// Handler, and stores the resulting decryption state on d. If d.trailer has no /Encrypt entry,
// initCrypt leaves d.crypt nil and returns nil.
func initCrypt(d *document, password string) error {
	encRef, ok := d.trailer["Encrypt"]
	if !ok || encRef == nil {
		return nil
	}
	encVal, err := d.resolve(encRef)
	if err != nil {
		return fmt.Errorf("encrypted: /Encrypt: %w", err)
	}
	enc, ok := encVal.(Dict)
	if !ok {
		return errors.New("encrypted: /Encrypt is not a dictionary")
	}
	filter, err := d.resolve(enc["Filter"])
	if err != nil {
		return fmt.Errorf("encrypted: /Filter: %w", err)
	}
	if filter != Name("Standard") {
		return fmt.Errorf("encrypted: unsupported /Filter %v", filter)
	}
	if sub, err := d.resolve(enc["SubFilter"]); err != nil {
		return fmt.Errorf("encrypted: /SubFilter: %w", err)
	} else if sub != nil {
		return fmt.Errorf("encrypted: unsupported /SubFilter %v", sub)
	}

	r, spec, err := readCryptVersion(d, enc)
	if err != nil {
		return err
	}
	oBytes, uBytes, pVal, err := readAuthFields(d, enc)
	if err != nil {
		return err
	}
	encMeta, err := readEncryptMetadata(d, enc)
	if err != nil {
		return err
	}
	id0, err := readFirstID(d)
	if err != nil {
		return err
	}

	stmMethod := cryptRC4
	var cfMap map[Name]cryptMethod
	cfBits := 0
	if spec.useCF {
		stmMethod, cfMap, cfBits, err = readCryptFilters(d, enc)
		if err != nil {
			return err
		}
	}
	keyBits, err := readKeyBits(d, enc, spec, cfBits)
	if err != nil {
		return err
	}

	fileKey := computeFileKey(password, oBytes, pVal, id0, r, keyBits/8, encMeta)
	authed, err := authenticateUser(fileKey, uBytes, id0, r)
	if err != nil {
		return err
	}
	if !authed {
		return errors.New("encrypted: password required")
	}
	d.crypt = &cryptState{
		key:       fileKey,
		stmMethod: stmMethod,
		cf:        cfMap,
	}
	return nil
}

// readCryptVersion extracts and validates /V and /R from enc against standardSpecs.
func readCryptVersion(d *document, enc Dict) (int, cryptSpec, error) {
	vv, err := d.resolve(enc["V"])
	if err != nil {
		return 0, cryptSpec{}, fmt.Errorf("encrypted: /V: %w", err)
	}
	rv, err := d.resolve(enc["R"])
	if err != nil {
		return 0, cryptSpec{}, fmt.Errorf("encrypted: /R: %w", err)
	}
	v, okV := asInt(vv)
	r, okR := asInt(rv)
	if !okV || !okR {
		return 0, cryptSpec{}, errors.New("encrypted: missing or invalid /V or /R")
	}
	spec, ok := standardSpecs[[2]int{v, r}]
	if !ok {
		return 0, cryptSpec{}, fmt.Errorf("encrypted: unsupported /V %d /R %d", v, r)
	}
	return r, spec, nil
}

// readAuthFields extracts the 32-byte /O and /U strings and the 32-bit /P integer from enc.
func readAuthFields(d *document, enc Dict) (oBytes, uBytes []byte, pVal uint32, err error) {
	ov, err := d.resolve(enc["O"])
	if err != nil {
		return nil, nil, 0, fmt.Errorf("encrypted: /O: %w", err)
	}
	oStr, ok := ov.(String)
	if !ok || len(oStr) != 32 {
		return nil, nil, 0, errors.New("encrypted: missing or invalid /O")
	}
	uv, err := d.resolve(enc["U"])
	if err != nil {
		return nil, nil, 0, fmt.Errorf("encrypted: /U: %w", err)
	}
	uStr, ok := uv.(String)
	if !ok || len(uStr) != 32 {
		return nil, nil, 0, errors.New("encrypted: missing or invalid /U")
	}
	pv, err := d.resolve(enc["P"])
	if err != nil {
		return nil, nil, 0, fmt.Errorf("encrypted: /P: %w", err)
	}
	pInt, ok := asInt(pv)
	if !ok || pInt < -(1<<31) || pInt > (1<<32)-1 {
		return nil, nil, 0, errors.New("encrypted: missing or invalid /P")
	}
	return []byte(oStr), []byte(uStr), uint32(int32(pInt)), nil
}

// readEncryptMetadata reads /EncryptMetadata from enc, defaulting to true when absent.
func readEncryptMetadata(d *document, enc Dict) (bool, error) {
	mv, ok := enc["EncryptMetadata"]
	if !ok {
		return true, nil
	}
	v, err := d.resolve(mv)
	if err != nil {
		return false, fmt.Errorf("encrypted: /EncryptMetadata: %w", err)
	}
	b, ok := v.(bool)
	if !ok {
		return false, errors.New("encrypted: /EncryptMetadata is not a boolean")
	}
	return b, nil
}

// readFirstID extracts the first byte string of d.trailer["ID"], or nil if /ID is absent.
func readFirstID(d *document) ([]byte, error) {
	idRef, ok := d.trailer["ID"]
	if !ok || idRef == nil {
		return nil, nil
	}
	idVal, err := d.resolve(idRef)
	if err != nil {
		return nil, fmt.Errorf("encrypted: /ID: %w", err)
	}
	arr, ok := idVal.(Array)
	if !ok || len(arr) != 2 {
		return nil, errors.New("encrypted: /ID must be a 2-element string array")
	}
	first, err := d.resolve(arr[0])
	if err != nil {
		return nil, fmt.Errorf("encrypted: /ID[0]: %w", err)
	}
	s0, ok := first.(String)
	if !ok {
		return nil, errors.New("encrypted: /ID[0] is not a string")
	}
	second, err := d.resolve(arr[1])
	if err != nil {
		return nil, fmt.Errorf("encrypted: /ID[1]: %w", err)
	}
	if _, ok := second.(String); !ok {
		return nil, errors.New("encrypted: /ID[1] is not a string")
	}
	return []byte(s0), nil
}

// readCryptFilters resolves /CF and /StmF for a V=4 encryption dictionary. It returns the default
// stream method, the parsed crypt-filter table, and the optional bit length declared on /StmF's
// crypt filter dictionary.
func readCryptFilters(d *document, enc Dict) (cryptMethod, map[Name]cryptMethod, int, error) {
	stmName := Name("Identity")
	if sv, ok := enc["StmF"]; ok {
		v, err := d.resolve(sv)
		if err != nil {
			return 0, nil, 0, fmt.Errorf("encrypted: /StmF: %w", err)
		}
		n, ok := v.(Name)
		if !ok {
			return 0, nil, 0, errors.New("encrypted: /StmF is not a name")
		}
		stmName = n
	}

	cfMap := map[Name]cryptMethod{"Identity": cryptIdentity}
	cfBits := map[Name]int{}
	cfAuth := map[Name]Name{"Identity": "DocOpen"}
	if cfRef, ok := enc["CF"]; ok {
		cfVal, err := d.resolve(cfRef)
		if err != nil {
			return 0, nil, 0, fmt.Errorf("encrypted: /CF: %w", err)
		}
		cfDict, ok := cfVal.(Dict)
		if !ok {
			return 0, nil, 0, errors.New("encrypted: /CF is not a dictionary")
		}
		for name, entryRef := range cfDict {
			ev, err := d.resolve(entryRef)
			if err != nil {
				return 0, nil, 0, fmt.Errorf("encrypted: /CF /%s: %w", name, err)
			}
			entry, ok := ev.(Dict)
			if !ok {
				return 0, nil, 0, fmt.Errorf("encrypted: /CF /%s is not a dictionary", name)
			}
			method, bits, authEvent, err := parseCryptFilterDict(d, entry)
			if err != nil {
				return 0, nil, 0, fmt.Errorf("encrypted: /CF /%s: %w", name, err)
			}
			cfMap[name] = method
			cfAuth[name] = authEvent
			if bits > 0 {
				cfBits[name] = bits
			}
		}
	}

	stmMethod, ok := cfMap[stmName]
	if !ok {
		return 0, nil, 0, fmt.Errorf("encrypted: unknown /StmF /%s", stmName)
	}
	if cfAuth[stmName] != Name("DocOpen") {
		return 0, nil, 0, fmt.Errorf("encrypted: /StmF /%s has unsupported /AuthEvent /%s",
			stmName, cfAuth[stmName])
	}
	return stmMethod, cfMap, cfBits[stmName], nil
}

// parseCryptFilterDict validates one /CF entry dictionary and returns its method, optional key
// length in bits (0 if /Length is omitted), and /AuthEvent (defaulting to /DocOpen).
func parseCryptFilterDict(d *document, entry Dict) (cryptMethod, int, Name, error) {
	authEvent := Name("DocOpen")
	if aeRef, ok := entry["AuthEvent"]; ok {
		ae, err := d.resolve(aeRef)
		if err != nil {
			return 0, 0, "", fmt.Errorf("/AuthEvent: %w", err)
		}
		n, ok := ae.(Name)
		if !ok || (n != Name("DocOpen") && n != Name("EFOpen")) {
			return 0, 0, "", fmt.Errorf("unsupported /AuthEvent %v", ae)
		}
		authEvent = n
	}
	method := cryptIdentity
	if cfmRef, ok := entry["CFM"]; ok {
		cfmVal, err := d.resolve(cfmRef)
		if err != nil {
			return 0, 0, "", fmt.Errorf("/CFM: %w", err)
		}
		cfm, ok := cfmVal.(Name)
		if !ok {
			return 0, 0, "", errors.New("/CFM is not a name")
		}
		m, ok := cfmMethods[cfm]
		if !ok {
			return 0, 0, "", fmt.Errorf("unsupported /CFM /%s", cfm)
		}
		method = m
	}
	bits := 0
	if lv, ok := entry["Length"]; ok {
		v, err := d.resolve(lv)
		if err != nil {
			return 0, 0, "", fmt.Errorf("/Length: %w", err)
		}
		n, ok := asInt(v)
		if !ok || n < 5 || n > 16 {
			return 0, 0, "", errors.New("invalid /Length in crypt filter")
		}
		bits = n * 8
	}
	return method, bits, authEvent, nil
}

// readKeyBits determines the encryption key length in bits from enc["Length"], cfBits, or
// spec.defaultBits, checking it against spec's valid range.
func readKeyBits(d *document, enc Dict, spec cryptSpec, cfBits int) (int, error) {
	if lv, ok := enc["Length"]; ok {
		v, err := d.resolve(lv)
		if err != nil {
			return 0, fmt.Errorf("encrypted: /Length: %w", err)
		}
		bits, ok := asInt(v)
		if !ok || bits%8 != 0 || bits < spec.minBits || bits > spec.maxBits {
			return 0, fmt.Errorf("encrypted: invalid /Length %v", v)
		}
		return bits, nil
	}
	if cfBits > 0 {
		if cfBits < spec.minBits || cfBits > spec.maxBits {
			return 0, fmt.Errorf("encrypted: invalid crypt filter /Length %d", cfBits/8)
		}
		return cfBits, nil
	}
	return spec.defaultBits, nil
}

// computeFileKey derives the file encryption key using ISO 32000-1 §7.6.3.3 Algorithm 2.
func computeFileKey(
	password string, oBytes []byte, pVal uint32, id0 []byte, rev, keyLen int, encMeta bool,
) []byte {
	var padded [32]byte
	n := copy(padded[:], password)
	copy(padded[n:], passwordPad[:])

	var pBuf [4]byte
	binary.LittleEndian.PutUint32(pBuf[:], pVal)

	h := md5.New()
	h.Write(padded[:])
	h.Write(oBytes)
	h.Write(pBuf[:])
	h.Write(id0)
	if rev >= 4 && !encMeta {
		h.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	}
	sum := h.Sum(nil)
	if rev >= 3 {
		for range 50 {
			next := md5.Sum(sum[:keyLen])
			sum = next[:]
		}
	}
	key := make([]byte, keyLen)
	copy(key, sum[:keyLen])
	return key
}

// authenticateUser verifies fileKey against uBytes per ISO 32000-1 §7.6.3.4 Algorithm 6: for rev 2
// it RC4-encrypts passwordPad and compares all 32 bytes (Algorithm 4); for rev 3 and 4 it hashes
// passwordPad and id0 with MD5, runs 20 RC4 passes, and compares the first 16 bytes (Algorithm 5).
// It returns (false, nil) only when the /U check does not match, and a non-nil error if uBytes or
// fileKey is malformed.
func authenticateUser(fileKey, uBytes, id0 []byte, rev int) (bool, error) {
	if len(uBytes) != 32 {
		return false, errors.New("encrypted: malformed /U length")
	}
	if rev == 2 {
		var got [32]byte
		if err := rc4XOR(fileKey, got[:], passwordPad[:]); err != nil {
			return false, fmt.Errorf("encrypted: RC4: %w", err)
		}
		return bytes.Equal(got[:], uBytes), nil
	}
	h := md5.New()
	h.Write(passwordPad[:])
	h.Write(id0)
	digest := h.Sum(nil)
	if err := rc4XOR(fileKey, digest, digest); err != nil {
		return false, fmt.Errorf("encrypted: RC4: %w", err)
	}
	tmpKey := make([]byte, len(fileKey))
	for i := 1; i <= 19; i++ {
		for j, b := range fileKey {
			tmpKey[j] = b ^ byte(i)
		}
		if err := rc4XOR(tmpKey, digest, digest); err != nil {
			return false, fmt.Errorf("encrypted: RC4: %w", err)
		}
	}
	return bytes.Equal(digest[:16], uBytes[:16]), nil
}

// decryptStream returns a freshly allocated copy of raw decrypted for indirect object (num, gen)
// using method (ISO 32000-1 §7.6.2 Algorithm 1). When method is cryptIdentity it returns a copy
// of raw unchanged.
func (c *cryptState) decryptStream(raw []byte, num, gen int, method cryptMethod) ([]byte, error) {
	if method == cryptIdentity {
		out := make([]byte, len(raw))
		copy(out, raw)
		return out, nil
	}
	objKey := deriveObjectKey(c.key, num, gen, method == cryptAES128)
	switch method {
	case cryptRC4:
		out := make([]byte, len(raw))
		if err := rc4XOR(objKey, out, raw); err != nil {
			return nil, fmt.Errorf("encrypted: RC4: %w", err)
		}
		return out, nil
	case cryptAES128:
		return decryptAES128CBC(objKey, raw)
	default:
		return nil, errors.New("encrypted: unsupported stream cipher")
	}
}

// streamDecryptor resolves the crypt method that applies to s and returns a shallow copy of s with
// any leading /Crypt filter removed so subsequent stream filters can run on the decrypted bytes.
func (c *cryptState) streamDecryptor(d *document, s Stream) (cryptMethod, Stream, error) {
	var filters, parms Array
	hasFilter := false
	fv, err := d.resolve(s.Dict["Filter"])
	if err != nil {
		return 0, s, fmt.Errorf("encrypted: /Filter: %w", err)
	}
	switch f := fv.(type) {
	case nil:
	case Name:
		filters = Array{f}
		hasFilter = true
	case Array:
		filters = f
		hasFilter = true
	default:
		return 0, s, errors.New("bad /Filter")
	}
	if !hasFilter || len(filters) == 0 || filters[0] != Name("Crypt") {
		return c.stmMethod, s, nil
	}

	dpv, err := d.resolve(s.Dict["DecodeParms"])
	if err != nil {
		return 0, s, fmt.Errorf("encrypted: /DecodeParms: %w", err)
	}
	switch p := dpv.(type) {
	case Dict:
		parms = Array{p}
	case Array:
		parms = p
	}
	name := Name("Identity")
	if len(parms) > 0 && parms[0] != nil {
		pv, err := d.resolve(parms[0])
		if err != nil {
			return 0, s, fmt.Errorf("encrypted: /Crypt /DecodeParms: %w", err)
		}
		pd, ok := pv.(Dict)
		if !ok {
			return 0, s, errors.New("encrypted: /Crypt /DecodeParms is not a dictionary")
		}
		if nv, ok := pd["Name"]; ok {
			rv, err := d.resolve(nv)
			if err != nil {
				return 0, s, fmt.Errorf("encrypted: /Crypt /Name: %w", err)
			}
			fn, ok := rv.(Name)
			if !ok {
				return 0, s, errors.New("encrypted: /Crypt /Name is not a name")
			}
			name = fn
		}
	}
	method, ok := c.cf[name]
	if !ok {
		if name == Name("Identity") {
			method = cryptIdentity
		} else {
			return 0, s, fmt.Errorf("encrypted: unknown /Crypt filter /%s", name)
		}
	}

	stripped := make(Dict, len(s.Dict))
	for k, v := range s.Dict {
		stripped[k] = v
	}
	if len(filters) == 1 {
		delete(stripped, "Filter")
		delete(stripped, "DecodeParms")
	} else {
		stripped["Filter"] = filters[1:]
		if len(parms) > 1 {
			stripped["DecodeParms"] = parms[1:]
		} else {
			delete(stripped, "DecodeParms")
		}
	}
	return method, Stream{Dict: stripped, Raw: s.Raw}, nil
}

// deriveObjectKey computes the per-object key for indirect object (num, gen) from fileKey
// (ISO 32000-1 §7.6.2 Algorithm 1).
func deriveObjectKey(fileKey []byte, num, gen int, aesMode bool) []byte {
	h := md5.New()
	h.Write(fileKey)
	h.Write([]byte{
		byte(num), byte(num >> 8), byte(num >> 16),
		byte(gen), byte(gen >> 8),
	})
	if aesMode {
		h.Write([]byte{'s', 'A', 'l', 'T'})
	}
	sum := h.Sum(nil)
	n := min(len(fileKey)+5, 16)
	out := make([]byte, n)
	copy(out, sum[:n])
	return out
}

// rc4XOR applies RC4 with key to src and writes the result into dst.
func rc4XOR(key, dst, src []byte) error {
	c, err := rc4.NewCipher(key)
	if err != nil {
		return err
	}
	c.XORKeyStream(dst, src)
	return nil
}

// decryptAES128CBC decrypts a 16-byte IV followed by PKCS#7-padded AES-128-CBC ciphertext into a
// freshly allocated slice.
func decryptAES128CBC(key, raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return []byte{}, nil
	}
	if len(raw) < 2*aes.BlockSize || len(raw)%aes.BlockSize != 0 {
		return nil, errors.New("encrypted: invalid AES stream length")
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("encrypted: AES key: %w", err)
	}
	iv := raw[:aes.BlockSize]
	ct := raw[aes.BlockSize:]
	out := make([]byte, len(ct))
	cipher.NewCBCDecrypter(blk, iv).CryptBlocks(out, ct)

	pad := int(out[len(out)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(out) {
		return nil, errors.New("encrypted: invalid AES padding")
	}
	for _, b := range out[len(out)-pad:] {
		if b != byte(pad) {
			return nil, errors.New("encrypted: invalid AES padding")
		}
	}
	return out[:len(out)-pad], nil
}
