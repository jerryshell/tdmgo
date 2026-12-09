package minerapp

import (
	"fmt"
	"io"
	"os"

	"go.laravel.com/config"

	"app/miner"
)

// envLogLevel names the variable that raises the process log above warnings.
const envLogLevel = "TDMGO_LOG_LEVEL"

// logCapacity is how many lines each stream keeps in memory for the interface.
const logCapacity = 1000

// newSystemLog keeps the last lines in memory for the interface and repeats
// the lines the level keeps on stderr, where pm2 writes them to a file that
// fail2ban reads. The lines it writes carry no prefix: the fail2ban filter
// matches a refusal at the start of its own shape.
//
// It also returns the level, so every account's stream keeps the same lines.
func newSystemLog(env *config.Env) (*miner.LogBuffer, miner.LogLevel) {
	log := miner.NewLogBuffer(logCapacity)

	name := env.String(envLogLevel, string(miner.LevelWarn))
	level, known := miner.ParseLogLevel(name)
	log.SetSink(os.Stderr, level)

	if !known {
		log.Warn("%s=%q is not error, warn, info or call, so the process log keeps warnings and errors", envLogLevel, name)
	}

	return log, level
}

// newAccountLog returns one account's log buffer: every line in memory for the
// interface, and the lines the level keeps on stderr, named with the account
// they belong to so one log file can hold several accounts.
func newAccountLog(accountID int64, level miner.LogLevel, out io.Writer) *miner.LogBuffer {
	log := miner.NewLogBuffer(logCapacity)
	log.SetSink(accountSink{accountID: accountID, out: out}, level)

	return log
}

// accountSink writes one account's lines to the process log, each line saying
// which account it came from.
type accountSink struct {
	accountID int64
	out       io.Writer
}

// Write prefixes the line and passes it on. A LogBuffer writes one line per
// call, so the prefix lands at the start of every line.
func (w accountSink) Write(line []byte) (int, error) {
	if _, err := fmt.Fprintf(w.out, "account=%d ", w.accountID); err != nil {
		return 0, err
	}

	return w.out.Write(line)
}
