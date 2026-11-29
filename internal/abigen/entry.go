package main

// The layout of an event entry, which depends on the system. An entry is what a green thread waits on in the event queue (a
// system handle registered with it, eventRegister, or a user event, eventUserNew), with a state word for each way it is waited on,
// reading and writing, readied by an event or a completion whose key is the entry. Windows' operations are overlapped, so its
// entry holds the OVERLAPPED of each mode (and, for a socket, the memory of its poll of AFD); on Linux and macOS the system holds
// nothing of an operation and the entry is its words alone.
//
// The runtime makes entries a block of the page heap at a time (entryBlockMake), so an entry starts at a multiple of its size
// and shares no cache line with a record of another kind. Its size is a whole number of lines of entryLineBytes, so the entries of
// two connections share a line only where a line is wider than that (Apple's cores', 128 bytes).

// absent is the place of a field that a system's entry does not have.
const absent = -1

// entryLineBytes is the cache line of x64 and of the arm64 Linux machines, which the size of an entry is a multiple of.
const entryLineBytes = 64

// entryRow is a row of the event entry's layout: its place in words on Windows and on the other systems (Linux and macOS), or
// absent.
type entryRow struct {
	name      string
	windows   int
	elsewhere int
	doc       string
}

// eventEntry is the event entry's layout, in the order of the words. The words that are written while a connection is in use (the two
// state words, which the poller and the green threads write, the kind the poller reads, the waiters' count and the closing flag)
// are the first seven, so they share the first line, and on Windows the OVERLAPPEDs, which the system writes as an operation
// completes, are on the lines after it.
var eventEntry = []entryRow{
	{"entryReadStateOffset", 0, 0,
		"where an event entry holds the state of a wait to read, or of a user event: the green thread that waits, eventQueued once an event came that no wait has taken, or what claimed the wake of the waiter (a deadline, a close, a cancel), exchanged atomically."},
	{"entryHandleOffset", 1, 1,
		"where an event entry holds its handle: the fd or the HANDLE registered, or for a user event the eventfd that signals it, on Linux, and the kqueue whose user event of the entry signals it, on macOS."},
	{"entryWriteStateOffset", 2, 2,
		"where an event entry holds the state of a wait to write, as entryReadStateOffset's."},
	{"entryKindOffset", 3, 3,
		"where an event entry holds what it is: free, a user event, or a handle."},
	{"entryClosingOffset", 4, 4,
		"where an event entry holds 1 once it is evicted, so its waits end and a wait after ends at once."},
	{"entryWaitingOffset", 5, 5,
		"where an event entry holds how many green threads are in a wait on it, stepped atomically: a close waits until none is."},
	{"entryLinkOffset", 6, 6,
		"where a free event entry holds the next of the scheduler's free list."},
	{"entryReadOverlappedOffset", 7, absent,
		"where an event entry holds the OVERLAPPED of a read of its handle, four words, whose completion readies the wait to read; only Windows' entry has it."},
	{"entryWriteOverlappedOffset", 11, absent,
		"where an event entry holds the OVERLAPPED of a write of its handle, four words, whose completion readies the wait to write; only Windows' entry has it."},
	{"entryOrphanOffset", 15, 7,
		"where a process's event entry holds the pid of the child whose exit it is watched for by no green thread (0 for none): the take of its event reaps the child and gives the entry back, and whoever exchanges the word to 0 first owns that. Other kinds of entry use the word for what they hold: on Windows a handle's entry says in it which of its modes has an operation in flight, and a socket's entry holds its base handle."},
	{"eventEntryBytes", 16, 8,
		"the size of an event entry: two lines on Windows, one on Linux and macOS."},
}

// same is whether the row has one place on every system.
func (r entryRow) same() bool {
	return r.windows == r.elsewhere
}

// words is the row's place on a system, absent where the system's entry lacks the field.
func (r entryRow) words(windows bool) int {
	if windows {
		return r.windows
	}
	return r.elsewhere
}

// entryConsts is the rows of the event entry's layout that a system has and that are, or are not, the same on every system, as
// the rows of the runtime's file.
func entryConsts(windows, same bool) []layoutConst {
	var rows []layoutConst
	for _, r := range eventEntry {
		if r.same() == same && r.words(windows) != absent {
			rows = append(rows, layoutConst{r.name, r.words(windows), false, toRuntime, r.doc})
		}
	}
	return rows
}
