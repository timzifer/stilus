module github.com/timzifer/stilus/bench

go 1.26.0

replace github.com/timzifer/stilus => ../

require (
	github.com/gogpu/gg v0.52.8
	github.com/timzifer/figure v0.15.2
	github.com/timzifer/stilus v0.0.0-00010101000000-000000000000
	golang.org/x/image v0.48.0
)

require (
	github.com/gogpu/gpucontext v0.32.1 // indirect
	github.com/gogpu/gputypes v0.9.2 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)
