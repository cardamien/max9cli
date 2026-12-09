package cmd

import "github.com/Cardamien/max9cli/db"

// requireTable refuses a command whose data the knowledge database does not have (for example a database built
// without network access has no Live Object Model reference), instead of answering "[not found]" for every name.
func requireTable(table, what string) error {
	conn, err := db.OpenDB(db.ResolveDBPath(flagDB))
	if err != nil {
		return err
	}
	defer conn.Close()
	var n int
	if conn.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n) != nil || n == 0 {
		return &exitCodeError{code: 1, msg: "this knowledge database has no " + what + "; rebuild it with dbbuild/ (README, Installation)"}
	}
	return nil
}
