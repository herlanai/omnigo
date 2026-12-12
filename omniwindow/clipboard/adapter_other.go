//go:build (!darwin && !windows && (!linux || android)) || (!amd64 && !arm64)

package clipboard

func openAdapter(Options) (adapter, error) { return nil, ErrUnsupported }
