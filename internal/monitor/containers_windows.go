package monitor

// Docker on Windows listens on a named pipe, which needs another library, so
// the command line tool is used instead.
var containerSockets = []string{}
