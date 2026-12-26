//go:build unix

package nativehelper

// OfAnotherBuild is a client like c whose binary was built for the helper source digest. It is for tests
// outside this package, which can import sharetest.
func OfAnotherBuild(c *Client, digest string) *Client {
	pins := c.pins
	pins.Digest = digest
	other := newClient(c.name, pins)
	other.exeDir = c.exeDir
	return other
}
