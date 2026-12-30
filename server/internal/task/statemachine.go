package task

var transitions = map[Status]map[Status]bool{
	Metadata:    {Waiting: true, Queued: true, Paused: true, Completed: true, Failed: true},
	Waiting:     {Queued: true, Streaming: true, Paused: true, Failed: true},
	Queued:      {Downloading: true, Paused: true, Completed: true, Failed: true},
	Downloading: {Paused: true, Queued: true, Completed: true, Failed: true},
	Streaming:   {Waiting: true, Paused: true, Failed: true},
	Paused:      {Queued: true, Streaming: true, Waiting: true, Failed: true},
	Completed:   {Queued: true, Paused: true, Failed: true},
	Failed:      {Metadata: true},
}

// CanTransition validates an explicit state change.
func CanTransition(from, to Status) bool { return from == to || transitions[from][to] }
