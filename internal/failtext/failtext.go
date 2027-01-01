package failtext

// The patterns are for lower-case text and hold no capturing group. They
// cover the socket errors as C, Go, Java, Node, Python, .NET and Windows
// word them, and the plain sentences of client libraries.
const (
	// Refused is an address that answered that nothing listens.
	Refused = `connection refused|connection to \S+ refused|` +
		`actively refused|\beconnrefused\b`
	// PortTaken is a program that cannot listen where it wants to.
	PortTaken = `address already in use|\beaddrinuse\b|` +
		`\bport \S+ (?:is |was )?already in use`
	// Reset is a connection cut from the other side.
	Reset = `connection reset|\beconnreset\b|` +
		`forcibly closed by the remote host`
	// ConnectTimeout is a connection nobody answered in time.
	ConnectTimeout = `i/o timeout|connection timed out|` +
		`\bconnection time-?out (?:to|while|connecting)\b|` +
		`\betimedout\b|\besockettimedout\b`
	// Timeout is anything that took too long: a call, or work that has
	// no other side.
	Timeout = ConnectTimeout + `|timed out|timeout expired|` +
		`deadline exceeded`
	// NoRoute is an address no packet reaches.
	NoRoute = `no route to host|(?:network|host) is unreachable|` +
		`\b(?:ehostunreach|enetunreach)\b`
	// NoSuchName is a name the DNS server says does not exist.
	NoSuchName = `no such host|name or service not known|` +
		`unknown ?host|name does not resolve|could not resolve host|` +
		`nodename nor servname provided|\benotfound\b|\bnxdomain\b`
	// DNSTimeout is a lookup no DNS server answered in time.
	DNSTimeout = `lookup \S+(?: on \S+)?: ` +
		`(?:(?:read|dial|write) udp \S+: )?i/o timeout|` +
		`temporary failure in name resolution|\beai_again\b`
	// Dropped is a call that got no answer at all: a connect that
	// timed out or found no route, or a lookup no DNS server answered.
	// It is all a dropped packet leaves: a refusal, a reset, a name
	// that does not exist or a certificate needs the other side to
	// answer.
	Dropped = `connect(?:ion)? timed out|\bconnect ?timeout|` +
		`connection time-?out (?:to|while|connecting)\b|\betimedout\b|` +
		`dial (?:tcp|udp)[46]? \S+: i/o timeout|` +
		`did not properly respond after a period of time|` +
		// libpq and pgx: the connect itself ran out of time.
		`connect(?:ion)? to [^\n]{1,200}?: timeout expired|` +
		`\bdial error[:\s(]{1,3}(?:timeout: )?context deadline exceeded|` +
		NoRoute + `|` + DNSTimeout
	// NoAnswer is a DNS server that did not answer: it says
	// nothing about the name.
	NoAnswer = `temporary failure in name resolution|` +
		`\beai_again\b|server misbehaving|\[errno -3\] try again`
	// LookupFailed is a lookup that failed for a reason the program
	// does not say: BusyBox words a missing name and a silent DNS server
	// alike ("wget: bad address 'db:8080'").
	LookupFailed = `\bbad address '`
	// Untrusted is a connection that was made and then not trusted.
	Untrusted = `x509:|tls: |handshake failure|sslhandshakeexception|` +
		`certificate has expired|certificate verify failed|` +
		`certificate is not yet valid|unable to verify the first ` +
		`certificate|self[- ]signed certificate`
	// CertExpired is a certificate refused for its dates: it has
	// expired or is not valid yet, as Go, OpenSSL, Java, Node, .NET and
	// rustls word it. A certificate refused for its signer is not.
	CertExpired = `certificate has expired|expired certificate|` +
		`certificate (?:is )?expired|\bcert_has_expired\b|` +
		`certificateexpiredexception|not yet valid|` +
		`\bcert_not_yet_valid\b|certificatenotyetvalidexception|` +
		`\bnottimevalid\b|invalid peer certificate: expired`
	// NoConnection is a client saying in plain words that a call
	// did not get through ("cannot connect to db:8080", "Can't reach
	// database server at db:5432"). It does not say how.
	NoConnection = `(?:could not|couldn't|cannot|can't|can not|` +
		`unable to|failed to|not possible to) (?:connect|reach)|` +
		`\bunabletoconnect on [\w.-]+:\d+`
	// CallFailed is a program's own sentence about a call to an address
	// that failed ("request to http://db:8080/ failed"). The other side
	// may have answered, with an error.
	CallFailed = `(?:request|call|connection|connect|fetch) to \S+ ` +
		`(?:has )?failed|(?:failed|error) (?:to )?(?:call|fetch|request|` +
		`query)(?:ing)? \S*://|` + NoConnection
)

// Denied is a store that answers but does not accept the caller's
// credentials: Redis, PostgreSQL, MySQL and MongoDB in their own words,
// and an HTTP server with status 401.
const Denied = `(?:\bhttp(?:/\d(?:\.\d)?)?|\bstatus(?:[ _]?code)?)["']?` +
	`[ :=]{1,3}["']?401\b|\b401 unauthorized\b|` +
	`\bnoauth\b|\bwrongpass\b|` +
	`password authentication failed|access denied for user|` +
	`\bauthentication failed\.?(?:$|["')])`

// Erring is a call that was answered, with an error of the other side: a
// server failure, or a refusal for calling too often. The status must be
// worded as one; a bare number is not.
const Erring = `(?:\bhttp(?:/\d(?:\.\d)?)?|\bstatus(?:[ _]?code)?|` +
	`\bresponded with|\breturned|\bresponse(?: code)?)["']?` +
	`[ :=]{1,3}["']?(?:429|50[0234])\b|` +
	`\b50[0234] (?:internal server error|bad gateway|` +
	`service (?:temporarily )?unavailable|gateway time-?out)|` +
	`\btoo many requests\b|\brate limit(?:ed)? exceeded\b|` +
	MeshRefuses + `|` + StoreRefuses + `|` + NoInstance

// NoInstance is a client-side load balancer or a proxy that found nothing
// running behind the service it was asked to call: Spring Cloud, Ribbon,
// Feign and Envoy in their own words. Most name no service.
const NoInstance = `\bservice instance cannot be null\b|` +
	`\bno servers available for service\b|` +
	`load balancer does not (?:contain an instance|have available server)|` +
	`\bno healthy upstream\b`

// MeshRefuses is Istio's answer to a call its policy denies.
const MeshRefuses = `rbac: access denied`

// StoreRefuses is a store that answers and will not do the work: it takes
// no writes, or no more connections, or data, or messages.
const StoreRefuses = StoreReadOnly + `|` + StoreFull + `|` +
	StoreNoMemory + `|` + StoreCannotSave + `|` + StoreReplicaCut + `|` +
	StoreBlocksPublish + `|` + StoreFewReplicas + `|` + StoreNoLeader

// StoreFewReplicas is Kafka with too few replicas in step to take a
// message.
const StoreFewReplicas = `\bnot_?enough_?replicas|` +
	`fewer in-sync replicas than required`

// StoreNoLeader is a Kafka partition that no broker leads.
const StoreNoLeader = `\bleader_not_available\b|` +
	`\bleadernotavailable(?:error|exception)?\b|` +
	`there is no leader for this topic-partition`

// StoreNoMemory is Redis at its memory limit with nothing to evict.
const StoreNoMemory = `oom command not allowed when used memory`

// StoreCannotSave is Redis refusing writes after a save that failed.
const StoreCannotSave = `\bmisconf (?:redis|valkey|errors writing)`

// StoreReplicaCut is a Redis replica that lost its primary and answers
// no reads.
const StoreReplicaCut = `\bmasterdown link with master`

// StoreBlocksPublish is RabbitMQ holding publishers back, in the reason
// it sends them.
const StoreBlocksPublish = `connection[. ](?:is )?blocked[^\n]{0,40}` +
	`low on (?:memory|disk)`

// StoreReadOnly is a database that takes no writes.
const StoreReadOnly = `running with the --(?:super-)?read-only option|` +
	`in a read-only transaction|` + StoreReplicaWrite + `|` +
	`\bnotwritableprimary\b`

// StoreReplicaWrite is a Redis replica that was asked to write.
const StoreReplicaWrite = `against a read only replica`

// StoreFull is a database that takes no more connections.
const StoreFull = `\btoo many connections\b|\btoo many clients already\b|` +
	`remaining connection slots are reserved|` +
	`max number of clients reached`

// Unreachable are the failures that got no answer at all.
const Unreachable = Timeout + `|` + NoRoute + `|` +
	NoConnection

// Unmet are all the failures of a call before anything was said on
// it: the other side was not reached, or refused.
const Unmet = Refused + `|` + Reset + `|` +
	Unreachable + `|` + NoSuchName + `|` + NoAnswer

// DiskFailed is a read or write of a file that failed or took too long,
// in the program's own words. A full disk is not among them: it has
// checks of its own.
const DiskFailed = `input/output error|read-only file ?system|\beio\b|` +
	`\b(?:writ|read|sync|flush|renam|open)(?:e|es|ing|s)? ` +
	`[^:]{0,40}?["']?/[\w.-]+(?:/[\w.-]+)*["']?:? ` +
	`(?:i/o )?(?:timed out|timeout|took too long)|` +
	`\b(?:fsync|fdatasync)\b[^:]{0,60}?(?:timed out|took too long|failed)`
