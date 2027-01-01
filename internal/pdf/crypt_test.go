// Copyright © 2026 Peter Williams. All rights reserved.

package pdf

// crypt_test.go tests Standard Security Handler authentication and object-stream decryption in
// crypt.go across RC4-40 (V=1/R=2), RC4-128 (V=2/R=3), V=4/R=4 RC4-128 and AES-128, encrypted
// /ObjStm streams, /EncryptMetadata false, /StmF /Identity, per-stream /Crypt overrides, and
// refusals for non-empty user passwords, unsupported schemes, and malformed encryption dicts.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

type encParams struct {
	v, r        int
	bits        int // 0 omits /Length from /Encrypt
	cfLenBytes  int // >0 writes /Length N inside /CF /StdCF
	p           int // signed permission flags
	userPass    string
	ownerPass   string
	id0         []byte
	omitID      bool
	encMeta     *bool // nil omits /EncryptMetadata (default true)
	stmF        string
	cfm         string
	extraCF     string
	indirectEnc bool
	objStm      bool
	streamCrypt string // optional per-stream /Crypt /Name override on /ObjStm
}

// makeOwnerValue builds a 32-byte /O value per ISO 32000-1 §7.6.3.4 Algorithm 3.
func makeOwnerValue(t *testing.T, ownerPass, userPass string, rev, keyLen int) []byte {
	t.Helper()
	if ownerPass == "" {
		ownerPass = userPass
	}
	var opad, upad [32]byte
	n := copy(opad[:], ownerPass)
	copy(opad[n:], passwordPad[:])
	n = copy(upad[:], userPass)
	copy(upad[n:], passwordPad[:])

	sum := md5.Sum(opad[:])
	if rev >= 3 {
		for range 50 {
			sum = md5.Sum(sum[:])
		}
	}
	okey := sum[:keyLen]
	out := make([]byte, 32)
	if err := rc4XOR(okey, out, upad[:]); err != nil {
		t.Fatal(err)
	}
	if rev >= 3 {
		tmp := make([]byte, keyLen)
		for i := 1; i <= 19; i++ {
			for j, b := range okey {
				tmp[j] = b ^ byte(i)
			}
			if err := rc4XOR(tmp, out, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out
}

// makeUserValue builds a 32-byte /U value per ISO 32000-1 §7.6.3.4 Algorithms 4 and 5.
func makeUserValue(t *testing.T, fileKey, id0 []byte, rev int) []byte {
	t.Helper()
	out := make([]byte, 32)
	if rev == 2 {
		if err := rc4XOR(fileKey, out, passwordPad[:]); err != nil {
			t.Fatal(err)
		}
		return out
	}
	h := md5.New()
	h.Write(passwordPad[:])
	h.Write(id0)
	digest := h.Sum(nil)
	if err := rc4XOR(fileKey, digest, digest); err != nil {
		t.Fatal(err)
	}
	tmp := make([]byte, len(fileKey))
	for i := 1; i <= 19; i++ {
		for j, b := range fileKey {
			tmp[j] = b ^ byte(i)
		}
		if err := rc4XOR(tmp, digest, digest); err != nil {
			t.Fatal(err)
		}
	}
	copy(out[:16], digest)
	return out
}

// encryptTestStream encrypts plain for object (num, gen) using method.
func encryptTestStream(
	t *testing.T, fileKey []byte, num, gen int, m cryptMethod, plain []byte,
) []byte {
	t.Helper()
	if m == cryptIdentity {
		return plain
	}
	objKey := deriveObjectKey(fileKey, num, gen, m == cryptAES128)
	if m == cryptRC4 {
		out := make([]byte, len(plain))
		if err := rc4XOR(objKey, out, plain); err != nil {
			t.Fatal(err)
		}
		return out
	}
	iv := []byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17,
		0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f}
	padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := make([]byte, len(plain)+padLen)
	copy(padded, plain)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	blk, err := aes.NewCipher(objKey)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, aes.BlockSize+len(padded))
	copy(out[:aes.BlockSize], iv)
	cipher.NewCBCEncrypter(blk, iv).CryptBlocks(out[aes.BlockSize:], padded)
	return out
}

func TestCryptEmptyPasswordCounts(t *testing.T) {
	f := false
	tr := true
	cases := []struct {
		name string
		ep   encParams
	}{
		{"rc4-40 classic", encParams{v: 1, r: 2, bits: 40, p: -60, ownerPass: "owner"}},
		{"rc4-40 default length", encParams{v: 1, r: 2, bits: 0, p: -60, ownerPass: "owner"}},
		{"rc4-40 objstm", encParams{v: 1, r: 2, bits: 0, p: -60, ownerPass: "owner", objStm: true,
			indirectEnc: true}},
		{"rc4-128 classic", encParams{v: 2, r: 3, bits: 128, p: -1340, ownerPass: "owner",
			indirectEnc: true}},
		{"rc4-128 default length 40", encParams{v: 2, r: 3, bits: 0, p: -1340, ownerPass: "owner",
			objStm: true}},
		{"rc4-128 objstm", encParams{v: 2, r: 3, bits: 128, p: -1340, ownerPass: "owner",
			objStm: true}},
		{"v4 rc4-128 objstm", encParams{v: 4, r: 4, bits: 128, p: -1052, ownerPass: "owner",
			cfm: "V2", stmF: "StdCF", objStm: true}},
		{"v4 aes-128 classic", encParams{v: 4, r: 4, bits: 128, p: -1052, ownerPass: "owner",
			cfm: "AESV2", stmF: "StdCF", indirectEnc: true}},
		{"v4 aes-128 objstm", encParams{v: 4, r: 4, bits: 128, cfLenBytes: 16, p: -1052,
			ownerPass: "owner", cfm: "AESV2", stmF: "StdCF", objStm: true, indirectEnc: true}},
		{"v4 aes-128 length from cf", encParams{v: 4, r: 4, bits: 0, cfLenBytes: 16, p: -1052,
			ownerPass: "owner", cfm: "AESV2", stmF: "StdCF", objStm: true}},
		{"v4 aes-128 encryptMetadata false", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", encMeta: &f, cfm: "AESV2", stmF: "StdCF", objStm: true}},
		{"v4 rc4-128 encryptMetadata true", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", encMeta: &tr, cfm: "V2", stmF: "StdCF", objStm: true}},
		{"v4 stmF identity skips decryption", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", cfm: "AESV2", stmF: "Identity", objStm: true}},
		{"v4 stmF omitted defaults identity", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", objStm: true}},
		{"v4 cfm none skips decryption", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", cfm: "None", stmF: "StdCF", objStm: true}},
		{"v4 per-stream crypt identity override", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", cfm: "AESV2", stmF: "StdCF", objStm: true,
			streamCrypt: "Identity"}},
		{"v4 unused EFOpen crypt filter allowed", encParams{v: 4, r: 4, bits: 128, p: -1052,
			ownerPass: "owner", cfm: "AESV2", stmF: "StdCF", objStm: true,
			extraCF: "/EffCF << /AuthEvent /EFOpen /CFM /AESV2 /Length 16 >>"}},
		{"v2 missing ID accepted when auth matches", encParams{v: 2, r: 3, bits: 128, p: -1340,
			ownerPass: "owner", omitID: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := buildEncryptedPDF(t, c.ep)
			orig := append([]byte(nil), in...)
			n, warns, err := CountPages(in)
			if err != nil || n != 3 || len(warns) > 0 {
				t.Fatalf("CountPages: got (%d, %v, %v); want (3, nil, nil)", n, warns, err)
			}
			if !bytes.Equal(in, orig) {
				t.Fatal("CountPages mutated input byte slice")
			}
		})
	}
}

func TestCryptEncryptMetadataMismatchRefuses(t *testing.T) {
	// Flipping /EncryptMetadata from false to true must fail authentication because Algorithm 2
	// hashes 0xFFFFFFFF only when /EncryptMetadata is false.
	f := false
	in := buildEncryptedPDF(t, encParams{
		v: 4, r: 4, bits: 128, p: -1052, ownerPass: "owner",
		encMeta: &f, cfm: "AESV2", stmF: "StdCF",
	})
	flipped := bytes.Replace(in, []byte("/EncryptMetadata false"), []byte("/EncryptMetadata true "), 1)
	if bytes.Equal(in, flipped) {
		t.Fatal("test setup did not replace /EncryptMetadata")
	}
	if n, _, err := CountPages(flipped); n != 0 || err == nil ||
		!strings.Contains(err.Error(), "password required") {
		t.Errorf("got (%d, %v); want password required error", n, err)
	}
}

func TestCryptWrongPasswordRefuses(t *testing.T) {
	cases := []struct {
		name string
		ep   encParams
	}{
		{"rc4-40 user password", encParams{v: 1, r: 2, bits: 40, p: -60, userPass: "test123"}},
		{"rc4-128 user password", encParams{v: 2, r: 3, bits: 128, p: -1340, userPass: "test123"}},
		{"v4 aes-128 user password", encParams{v: 4, r: 4, bits: 128, p: -1052,
			userPass: "test123", cfm: "AESV2", stmF: "StdCF", objStm: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := buildEncryptedPDF(t, c.ep)
			n, _, err := CountPages(in)
			if n != 0 || err == nil || !strings.Contains(err.Error(), "encrypted: password required") {
				t.Errorf("got (%d, %v); want encrypted: password required", n, err)
			}
		})
	}
}

func TestCryptRefusesMalformedAndUnsupported(t *testing.T) {
	zero32 := strings.Repeat("00", 32)
	short16 := strings.Repeat("00", 16)
	withTrailer := func(extra string) []byte {
		return classic(3, "<< /Size 6 /Root 1 0 R "+extra+" >>").Bytes()
	}
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"encrypt not dict", withTrailer("/Encrypt 123"), "/Encrypt is not a dictionary"},
		{"unsupported filter", withTrailer("/Encrypt << /Filter /PubSec /V 4 /R 4 >>"),
			"unsupported /Filter"},
		{"unsupported subfilter", withTrailer(
			"/Encrypt << /Filter /Standard /SubFilter /adbe.pkcs7.s5 /V 4 /R 4 >>"),
			"unsupported /SubFilter"},
		{"missing V and R", withTrailer("/Encrypt << /Filter /Standard >>"),
			"missing or invalid /V or /R"},
		{"unsupported V5 R5", withTrailer("/Encrypt << /Filter /Standard /V 5 /R 5 >>"),
			"unsupported /V 5 /R 5"},
		{"unsupported V5 R6", withTrailer("/Encrypt << /Filter /Standard /V 5 /R 6 >>"),
			"unsupported /V 5 /R 6"},
		{"mismatched V1 R3", withTrailer("/Encrypt << /Filter /Standard /V 1 /R 3 >>"),
			"unsupported /V 1 /R 3"},
		{"short O", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>", short16, zero32)),
			"missing or invalid /O"},
		{"short U", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>", zero32, short16)),
			"missing or invalid /U"},
		{"missing P", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> >>", zero32, zero32)),
			"missing or invalid /P"},
		{"bad EncryptMetadata", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 4 /R 4 /O <%s> /U <%s> /P -4 /EncryptMetadata 1 >>",
			zero32, zero32)), "/EncryptMetadata is not a boolean"},
		{"bad ID type", withTrailer(fmt.Sprintf(
			"/ID (notarray) /Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "/ID must be a 2-element string array"},
		{"empty ID array", withTrailer(fmt.Sprintf(
			"/ID [] /Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "/ID must be a 2-element string array"},
		{"single-element ID", withTrailer(fmt.Sprintf(
			"/ID [<0102>] /Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "/ID must be a 2-element string array"},
		{"bad ID[0] type", withTrailer(fmt.Sprintf(
			"/ID [123 <0102>] /Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "/ID[0] is not a string"},
		{"bad ID[1] type", withTrailer(fmt.Sprintf(
			"/ID [<0102> 123] /Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "/ID[1] is not a string"},
		{"dangling ref in U", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 1 /R 2 /O <%s> /U 99 0 R /P -4 >>", zero32)),
			"missing or invalid /U"},
		{"unsupported CFM AESV3", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 4 /R 4 /Length 128 /O <%s> /U <%s> /P -4 "+
				"/CF << /StdCF << /CFM /AESV3 >> >> /StmF /StdCF >>", zero32, zero32)),
			"unsupported /CFM /AESV3"},
		{"unknown StmF", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 4 /R 4 /Length 128 /O <%s> /U <%s> /P -4 "+
				"/StmF /Missing >>", zero32, zero32)), "unknown /StmF /Missing"},
		{"StmF EFOpen refused", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 4 /R 4 /Length 128 /O <%s> /U <%s> /P -4 "+
				"/CF << /StdCF << /AuthEvent /EFOpen /CFM /AESV2 >> >> /StmF /StdCF >>",
			zero32, zero32)), "unsupported /AuthEvent /EFOpen"},
		{"invalid Length for V1", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 1 /R 2 /Length 128 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "invalid /Length"},
		{"invalid Length not multiple of 8", withTrailer(fmt.Sprintf(
			"/Encrypt << /Filter /Standard /V 2 /R 3 /Length 44 /O <%s> /U <%s> /P -4 >>",
			zero32, zero32)), "invalid /Length"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, _, err := CountPages(c.in)
			if n != 0 || err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got (%d, %v); want error containing %q", n, err, c.want)
			}
		})
	}
}

func TestDecryptAES128CBCEdges(t *testing.T) {
	key := make([]byte, 16)
	if out, err := decryptAES128CBC(key, nil); err != nil || len(out) != 0 {
		t.Errorf("empty stream: got (%v, %v); want empty, nil", out, err)
	}
	if _, err := decryptAES128CBC(key, make([]byte, 16)); err == nil ||
		!strings.Contains(err.Error(), "invalid AES stream length") {
		t.Errorf("short stream: got %v; want invalid AES stream length", err)
	}
	if _, err := decryptAES128CBC(key, make([]byte, 33)); err == nil ||
		!strings.Contains(err.Error(), "invalid AES stream length") {
		t.Errorf("unaligned stream: got %v; want invalid AES stream length", err)
	}
	// Encrypt a block whose final byte is 0x00 (invalid PKCS#7 padding).
	blk, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 32)
	plain := make([]byte, 16) // all zeros → pad byte 0 is invalid
	cipher.NewCBCEncrypter(blk, raw[:16]).CryptBlocks(raw[16:], plain)
	if _, err := decryptAES128CBC(key, raw); err == nil ||
		!strings.Contains(err.Error(), "invalid AES padding") {
		t.Errorf("bad padding: got %v; want invalid AES padding", err)
	}
}

func TestCryptCorruptIDAndU(t *testing.T) {
	// Flipping a byte in /ID[0] or /U invalidates key authentication (password required), while
	// malformed auth inputs to authenticateUser return a distinct error.
	id0 := []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
		0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe}
	valid := buildEncryptedPDF(t, encParams{
		v: 4, r: 4, bits: 128, p: -1052, ownerPass: "owner",
		id0: id0, cfm: "AESV2", stmF: "StdCF",
	})

	idHex := []byte(hex.EncodeToString(id0))
	corruptIDHex := append([]byte(nil), idHex...)
	corruptIDHex[0] = 'f'
	corruptID := bytes.Replace(valid, idHex, corruptIDHex, 1)
	if bytes.Equal(valid, corruptID) {
		t.Fatal("test setup did not corrupt /ID")
	}
	if n, _, err := CountPages(corruptID); n != 0 || err == nil ||
		!strings.Contains(err.Error(), "encrypted: password required") {
		t.Errorf("corrupt /ID: got (%d, %v); want encrypted: password required", n, err)
	}

	uIdx := bytes.Index(valid, []byte("/U <"))
	if uIdx < 0 {
		t.Fatal("test setup could not locate /U")
	}
	corruptU := append([]byte(nil), valid...)
	if corruptU[uIdx+4] == '0' {
		corruptU[uIdx+4] = '1'
	} else {
		corruptU[uIdx+4] = '0'
	}
	if n, _, err := CountPages(corruptU); n != 0 || err == nil ||
		!strings.Contains(err.Error(), "encrypted: password required") {
		t.Errorf("corrupt /U: got (%d, %v); want encrypted: password required", n, err)
	}

	if ok, err := authenticateUser(make([]byte, 16), make([]byte, 16), id0, 4); ok || err == nil ||
		!strings.Contains(err.Error(), "malformed /U length") {
		t.Errorf("short /U: got (%v, %v); want malformed /U length error", ok, err)
	}
	if ok, err := authenticateUser(nil, make([]byte, 32), id0, 2); ok || err == nil ||
		!strings.Contains(err.Error(), "encrypted: RC4:") {
		t.Errorf("empty RC4 key: got (%v, %v); want encrypted: RC4 error", ok, err)
	}
}

// buildEncryptedPDF constructs a valid 3-page classic or /ObjStm PDF encrypted according to `ep`.
func buildEncryptedPDF(t *testing.T, ep encParams) []byte {
	t.Helper()
	keyBits := ep.bits
	if keyBits == 0 {
		if ep.cfLenBytes > 0 {
			keyBits = ep.cfLenBytes * 8
		} else if ep.v == 4 {
			keyBits = 128
		} else {
			keyBits = 40
		}
	}
	keyLen := keyBits / 8
	id0 := ep.id0
	if ep.omitID {
		id0 = nil
	} else if id0 == nil {
		id0 = []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
			0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe}
	}
	encMeta := true
	if ep.encMeta != nil {
		encMeta = *ep.encMeta
	}

	oBytes := makeOwnerValue(t, ep.ownerPass, ep.userPass, ep.r, keyLen)
	fileKey := computeFileKey(ep.userPass, oBytes, uint32(int32(ep.p)), id0, ep.r, keyLen, encMeta)
	uBytes := makeUserValue(t, fileKey, id0, ep.r)

	var encDict strings.Builder
	fmt.Fprintf(&encDict, "<< /Filter /Standard /V %d /R %d /P %d /O <%s> /U <%s>",
		ep.v, ep.r, ep.p, hex.EncodeToString(oBytes), hex.EncodeToString(uBytes))
	if ep.bits > 0 {
		fmt.Fprintf(&encDict, " /Length %d", ep.bits)
	}
	if ep.encMeta != nil {
		fmt.Fprintf(&encDict, " /EncryptMetadata %t", *ep.encMeta)
	}
	if ep.v == 4 {
		if ep.cfm != "" || ep.extraCF != "" {
			encDict.WriteString(" /CF <<")
			if ep.cfm != "" {
				fmt.Fprintf(&encDict, " /StdCF << /AuthEvent /DocOpen /CFM /%s", ep.cfm)
				if ep.cfLenBytes > 0 {
					fmt.Fprintf(&encDict, " /Length %d", ep.cfLenBytes)
				}
				encDict.WriteString(" >>")
			}
			if ep.extraCF != "" {
				encDict.WriteString(" " + ep.extraCF)
			}
			encDict.WriteString(" >>")
		}
		if ep.stmF != "" {
			fmt.Fprintf(&encDict, " /StmF /%s", ep.stmF)
		}
	}
	encDict.WriteString(" >>")

	idClause := ""
	if !ep.omitID {
		h := hex.EncodeToString(id0)
		idClause = fmt.Sprintf(" /ID [<%s> <%s>]", h, h)
	}

	if !ep.objStm {
		w := newPDF("1.4")
		w.obj(1, catalog)
		w.obj(2, pagesNode("3 0 R 4 0 R 5 0 R", 3))
		rows := []xrow{{0, -1, 65535}, {1, w.off[1], 0}, {2, w.off[2], 0}}
		for n := 3; n <= 5; n++ {
			w.obj(n, page)
			rows = append(rows, xrow{n, w.off[n], 0})
		}
		size := 6
		encClause := " /Encrypt " + encDict.String()
		if ep.indirectEnc {
			w.obj(6, encDict.String())
			rows = append(rows, xrow{6, w.off[6], 0})
			size = 7
			encClause = " /Encrypt 6 0 R"
		}
		trailer := fmt.Sprintf("<< /Size %d /Root 1 0 R%s%s >>", size, encClause, idClause)
		w.table(rows, trailer)
		return w.Bytes()
	}

	w := newPDF("1.5")
	data, first := objStm([]int{1, 2, 3, 4, 5}, []string{
		catalog, pagesNode("3 0 R 4 0 R 5 0 R", 3), page, page, page,
	})
	streamBytes := deflate(data)

	method := cryptRC4
	if ep.v == 4 {
		switch {
		case ep.streamCrypt == "Identity":
			method = cryptIdentity
		case ep.stmF == "" || ep.stmF == "Identity":
			method = cryptIdentity
		case ep.cfm == "AESV2":
			method = cryptAES128
		case ep.cfm == "None":
			method = cryptIdentity
		}
	}
	streamBytes = encryptTestStream(t, fileKey, 6, 0, method, streamBytes)

	filterClause := "/Filter /FlateDecode"
	if ep.streamCrypt != "" {
		filterClause = fmt.Sprintf("/Filter [/Crypt /FlateDecode] /DecodeParms [<< /Name /%s >> null]",
			ep.streamCrypt)
	}
	w.stream(6, fmt.Sprintf("/Type /ObjStm /N 5 /First %d %s", first, filterClause), streamBytes)

	encClause := " /Encrypt " + encDict.String()
	rows := [][3]int{{0, 0, 65535}}
	for i := range 5 {
		rows = append(rows, [3]int{2, 6, i})
	}
	rows = append(rows, [3]int{1, w.off[6], 0})
	xrefObj := 7
	if ep.indirectEnc {
		w.obj(7, encDict.String())
		rows = append(rows, [3]int{1, w.off[7], 0})
		encClause = " /Encrypt 7 0 R"
		xrefObj = 8
	}
	xs := w.Len()
	rows = append(rows, [3]int{1, xs, 0})
	xrefData := deflate(xrefRows([3]int{1, 2, 2}, rows))
	xrefDict := fmt.Sprintf(
		"/Type /XRef /Size %d /W [1 2 2] /Root 1 0 R%s%s /Filter /FlateDecode",
		xrefObj+1, encClause, idClause)
	w.stream(xrefObj, xrefDict, xrefData)
	fmt.Fprintf(w, "startxref\n%d\n%%%%EOF\n", xs)
	return w.Bytes()
}

func TestCryptTables(t *testing.T) {
	wantSpecs := [][2]int{{1, 2}, {2, 3}, {4, 4}}
	if len(standardSpecs) != len(wantSpecs) {
		t.Fatalf("standardSpecs has %d rows, want %d", len(standardSpecs), len(wantSpecs))
	}
	for _, k := range wantSpecs {
		if _, ok := standardSpecs[k]; !ok {
			t.Errorf("standardSpecs missing (%d, %d)", k[0], k[1])
		}
	}

	wantCFM := []Name{"None", "V2", "AESV2"}
	if len(cfmMethods) != len(wantCFM) {
		t.Fatalf("cfmMethods has %d rows, want %d", len(cfmMethods), len(wantCFM))
	}
	for _, k := range wantCFM {
		if _, ok := cfmMethods[k]; !ok {
			t.Errorf("cfmMethods missing /%s", k)
		}
	}
}
