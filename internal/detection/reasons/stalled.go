package reasons

const (
	// ContainerMemoryStalled is a container whose processes stand still
	// most of the time waiting for memory: it runs, and does next to
	// nothing.
	ContainerMemoryStalled = "ContainerMemoryStalled"
	// ContainerDiskStalled is the same for the disk.
	ContainerDiskStalled = "ContainerDiskStalled"
)
