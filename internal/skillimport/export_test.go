package skillimport

func (f *Fetcher) WithLimits(maxArchiveBytes, maxExtractedBytes int64) *Fetcher {
	limited := *f
	limited.maxArchiveBytes = maxArchiveBytes
	limited.maxExtractedBytes = maxExtractedBytes
	return &limited
}
