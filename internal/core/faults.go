package core

func (s *Server) demoFault(q *request, name, partyID string) (bool, error) {
	if !s.cfg.Demo {
		return false, nil
	}
	var enabled bool
	e := q.tx.QueryRow(q.ctx(), `SELECT EXISTS(SELECT 1 FROM demo_faults WHERE name=$1 AND enabled AND (party_id IS NULL OR party_id::text=$2))`, name, partyID).Scan(&enabled)
	return enabled, e
}
