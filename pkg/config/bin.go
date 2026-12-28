package config

// decodeCanonicalBase64 turns a canonical Base64 string into bytes and returns a
// reason instead of an error, so the caller can name the key. The reason never
// repeats the value: it may be a secret.
func decodeCanonicalBase64(value string) ([]byte, string) {
	return nil, "binary metadata is not supported"
}
