package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The classes below are short phrases that database servers, caches,
// brokers, RPC stacks, TLS libraries and language runtimes print. They
// are markers only: a few words that identify the message, kept in
// lower case. The scorer still needs a candidate the engine already
// has; a class never names a cause of its own.

// connectionDictionary adds the server and client sentences of a peer
// that is up but not taking calls, or a call that does not arrive.
var connectionDictionary = []string{"too many connections",
	"the database system is starting up",
	"the database system is shutting down", "redis is loading",
	"code = unavailable", "statuscode.unavailable",
	"code = deadlineexceeded", "all broker connections are down",
	"broker transport failure", "can't connect to mysql server",
	"could not connect to server", "connection reset by peer"}

// configDictionary adds the parse errors of JSON, YAML, TOML and
// environment settings in Java, Python, Node and .NET programs.
var configDictionary = []string{"in json at position",
	"unexpected end of json input", "jsondecodeerror",
	"jsonparseexception", "jsonreaderexception",
	"expecting property name enclosed", "yaml.scanner.scannererror",
	"yaml.parser.parsererror", "mapping values are not allowed",
	"did not find expected", "tomldecodeerror", "invalid toml",
	"numberformatexception", "formatexception: input string",
	"invalid literal for int()"}

// unknownFlagClass is a program that refuses its own command line, which
// the workload's template holds. A flag may also be read from a config
// object, so that is not argued against.
var unknownFlagClass = errorClass{
	name: "a command-line flag the program does not know",
	kind: "an unknown flag",
	markers: []string{"unrecognized option", "unrecognized argument",
		"unknown flag", "unknown shorthand flag",
		"flag provided but not defined", "unknown option '-"},
	fits: codeKinds,
}

var expiredCertificateClass = errorClass{
	name: "an expired certificate",
	kind: "an expired certificate",
	markers: []string{"certificate has expired", "certificate is expired",
		"certificateexpiredexception", "certificate expired"},
	fits: append([]inventory.Kind{kube.KindRegistry}, configKinds...),
	misfits: append([]inventory.Kind{kube.KindNode,
		kube.KindNetworkPolicy}, codeKinds...),
	peerKinds: configKinds,
}

var rejectedCertificateClass = errorClass{
	name: "a certificate the program rejects",
	kind: "an untrusted or invalid certificate",
	markers: []string{"x509: certificate is valid for",
		"pkix path building failed", "unable to verify the first " +
			"certificate", "self-signed certificate",
		"self signed certificate", "sslhandshakeexception",
		"certificate verify failed"},
	fits:    configKinds,
	misfits: []inventory.Kind{kube.KindNode, kube.KindNetworkPolicy},
}

var rejectedCredentialsClass = errorClass{
	name: "credentials the server rejects",
	kind: "rejected credentials",
	markers: []string{"password authentication failed",
		"access denied for user", "noauth authentication",
		"wrongpass", "invalid credentials", "sasl authentication failed",
		"invalid username or password", "authentication failed for"},
	fits:        configKinds,
	misfits:     networkKinds,
	addressKeys: true,
}

var missingSchemaClass = errorClass{
	name: "a database object the schema lacks",
	kind: "a missing database table or column",
	markers: []string{"relation \"*\" does not exist",
		"column \"*\" does not exist", "no such table", "no such column",
		"unknown column", "' doesn't exist", "error 1146", "error 1054",
		"(42s02)", "base table or view not found", "ora-00942",
		"undefinedtable", "undefinedcolumn", "sqlstate 42p01"},
	fits:    append(append([]inventory.Kind{}, codeKinds...), configKinds...),
	misfits: networkKinds,
}

var fullDiskClass = errorClass{
	name: "a disk that is full or read-only",
	kind: "no disk space or a read-only filesystem",
	markers: []string{"no space left on device", "read-only file system",
		"disk quota exceeded", "could not extend file", "enospc"},
	// A file watch the kernel refused says ENOSPC too; no disk is full.
	except: watchLimitPattern,
	fits:   []inventory.Kind{kube.KindPVC, kube.KindPV, kube.KindNode},
	misfits: []inventory.Kind{kube.KindConfigMap, kube.KindSecret,
		kube.KindNetworkPolicy, kube.KindService},
}

var forbiddenClass = errorClass{
	name: "an API request the cluster forbids",
	kind: "a forbidden request",
	markers: []string{"is forbidden: user", "cannot list resource",
		"cannot get resource", "cannot watch resource",
		"cannot create resource", "cannot patch resource",
		"cannot update resource"},
	fits: append([]inventory.Kind{kube.KindAccount}, rbacKinds...),
	misfits: []inventory.Kind{kube.KindNode, kube.KindNetworkPolicy,
		kube.KindService},
}
