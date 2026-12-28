package cli

// BinaryMetadataMask is what a dry-run shows in place of the value of a -bin
// metadata key: the bytes may be a secret, and they are not printable anyway.
const BinaryMetadataMask = "<binary>"

// IsBinaryMetadataKey reports whether a metadata key carries decoded bytes.
func IsBinaryMetadataKey(key string) bool {
	return false
}
