//go:build ignore

// easyjson v0.9.2 emits exact string switches for struct fields. Fold only
// their dispatch keys; map keys and raw JSON values are application data.
package main

import (
	"bytes"
	"log"
	"os"
)

func main() {
	const file = "http_json_easyjson.go"
	code, err := os.ReadFile(file)
	if err != nil {
		log.Fatal(err)
	}
	before := []byte("key := in.UnsafeFieldName(false)\n\t\tin.WantColon()\n\t\tswitch key {")
	after := []byte("key := in.UnsafeFieldName(false)\n\t\tin.WantColon()\n\t\tswitch foldJSONField(key) {")
	count := bytes.Count(code, before)
	if count == 0 || count != bytes.Count(code, []byte("switch key {")) {
		log.Fatal("unexpected easyjson field switch; check generated decoders")
	}
	if err := os.WriteFile(file, bytes.ReplaceAll(code, before, after), 0o644); err != nil {
		log.Fatal(err)
	}
}
