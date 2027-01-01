module github.com/timzifer/stilus/bench

go 1.27.0

replace github.com/timzifer/stilus => ../

require (
	github.com/gogpu/gg v0.52.14
	github.com/timzifer/figure v0.15.2
	github.com/timzifer/stilus v0.0.0-00010101000000-000000000000
	golang.org/x/image v0.49.0
)

require (
	github.com/gogpu/gpucontext v0.32.3 // indirect
	github.com/gogpu/gputypes v0.9.3 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
