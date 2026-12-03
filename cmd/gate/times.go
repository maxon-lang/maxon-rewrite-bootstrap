package main

import "time"

// stepTime is how long a step took.
type stepTime struct {
	name    string
	elapsed time.Duration
}

// stepTimes are the times of the steps that a landing's gates ran (focused.go), which its line reports. Every time in it is working
// time: gate/ times its steps while the landing holds the machine's lock (workclock.go).
var stepTimes []stepTime
