#!/usr/local/bin/php -q
<?php
/*
 * Installed by MagiRack. It sends the state and the logs of this firewall to
 * MagiRack, encrypted with a key that only the two of them know. It changes
 * nothing and opens no port.
 *
 * Without an argument it keeps running. With "state" it prints the state once.
 */

const ADDRESS = '{{ADDRESS}}';
const KEY = '{{KEY}}';
const VERSION = 3;

const LOGS = ['system', 'filter', 'gateways', 'dhcpd', 'auth', 'openvpn', 'ipsec', 'wireguard', 'ppp', 'resolver', 'routing', 'ntpd'];
/** Lines of every log to look back at after a start. */
const LOOK_BACK = 1500;
/** Seconds after which all of them have been read for sure. */
const LOOK_BACK_TIME = 300;
/** Lines that wait while MagiRack does not answer. Every log has to fit, because they all come at once after a start. */
const MOST_WAITING = 20000;
const MOST_AT_ONCE = 1500;
const LONGEST_LINE = 1000;
const MOST_LEASES = 2000;

/** In seconds. */
const STATE_EVERY = 30;
/** While a UPS runs on battery, which may not last long. */
const STATE_EVERY_ON_BATTERY = 10;
const STATE_PATIENCE = 60;
const SEND_EVERY = 3;
const LONGEST_RETRY = 60;
const TIMEOUT = 15;

if (($argv[1] ?? '') === 'state') {
	ini_set('display_errors', '0');
	ob_start();
	foreach (['config.inc', 'functions.inc', 'gwlb.inc', 'system.inc', 'service-utils.inc', 'openvpn.inc', 'notices.inc'] as $library) {
		require_once($library);
	}
	$state = state();
	ob_end_clean();
	echo json_encode($state, JSON_INVALID_UTF8_SUBSTITUTE), "\n";
	exit(0);
}
follow();

/* The state. Every part can be missing in another version of pfSense, without harm to the rest. */

function state(): array {
	$problems = [];
	$parts = [
		'interfaces' => 'interfaces', 'gateways' => 'gateways', 'dynamicDNS' => 'dynamic_dns', 'leases' => 'leases', 'services' => 'services',
		'vpn' => 'vpn', 'temperatures' => 'temperatures', 'update' => 'update', 'notices' => 'notices', 'rules' => 'rules',
		'ups' => 'ups', 'start' => 'start',
	];
	$state = [];
	foreach ($parts as $name => $read) {
		try {
			$state[$name] = $read();
		} catch (Throwable $error) {
			$problems[] = "$name: {$error->getMessage()}";
		}
	}
	return $state + ['problems' => $problems];
}

/** Entries of the configuration. Empty ones are left out. */
function entries(string $path): array {
	$entries = config_get_path($path, []);
	return is_array($entries) ? array_filter($entries, fn($entry) => is_array($entry) && $entry) : [];
}

function interfaces(): array {
	$names = [];
	foreach (get_configured_interface_with_descr() as $interface => $name) {
		$names[] = ['device' => (string) get_real_interface($interface), 'name' => (string) $name];
	}
	return $names;
}

function gateways(): array {
	$gateways = [];
	foreach (return_gateways_array() as $name => $gateway) {
		$entry = [
			'name' => (string) $name,
			'interface' => (string) ($gateway['friendlyifdescr'] ?? $gateway['interface'] ?? ''),
			'address' => (string) ($gateway['gateway'] ?? ''),
			'default' => !empty($gateway['isdefaultgw']),
			'watched' => !isset($gateway['monitor_disable']),
			'down' => isset($gateway['force_down']),
			'monitor' => (string) ($gateway['monitor'] ?? ''),
			'delay' => null, 'deviation' => null, 'loss' => null,
			'delayLimits' => [(float) ($gateway['latencylow'] ?? 0) ?: 200.0, (float) ($gateway['latencyhigh'] ?? 0) ?: 500.0],
			'lossLimits' => [(float) ($gateway['losslow'] ?? 0) ?: 10.0, (float) ($gateway['losshigh'] ?? 0) ?: 20.0],
		];
		foreach (glob("/var/run/dpinger_{$name}~*.sock") ?: [] as $file) {
			$socket = @stream_socket_client("unix://$file", $code, $message, 2);
			if (!$socket) {
				continue;
			}
			stream_set_timeout($socket, 2);
			$answer = explode(' ', trim((string) stream_get_contents($socket)));
			fclose($socket);
			// Right after its start it answers with zeros. Times are in microseconds.
			if (count($answer) === 4 && ($answer[2] !== '0' || $answer[3] !== '0')) {
				$entry['delay'] = $answer[1] / 1000;
				$entry['deviation'] = $answer[2] / 1000;
				$entry['loss'] = (float) $answer[3];
			}
		}
		$gateways[] = $entry;
	}
	return $gateways;
}

function dynamic_dns(): array {
	global $g, $dyndns_split_domain_types;
	$names = [];
	$add = function (array $entry, string $type, string $host, string $file) use (&$names, $g) {
		$cached = '';
		$updated = 0;
		foreach (['', '_v6'] as $kind) {
			$content = @file_get_contents("{$g['conf_path']}/dyndns_{$entry['interface']}{$type}" . escapeshellarg($host) . "{$file}{$kind}.cache");
			if ($content && !$cached) {
				[$cached, $updated] = array_pad(explode('|', trim($content)), 2, 0);
			}
		}
		$now = (string) (str_contains($cached, ':') ? get_interface_ipv6($entry['interface']) : get_interface_ip($entry['interface']));
		$names[] = [
			'host' => $host, 'provider' => trim($type, '_'), 'enabled' => isset($entry['enable']), 'address' => $cached, 'updated' => (int) $updated,
			// Behind another router pfSense does not know the address that the internet sees.
			'current' => is_public($now) ? $now : '',
		];
	};
	foreach (entries('dyndnses/dyndns') as $entry) {
		$host = (string) ($entry['host'] ?? '');
		if (in_array($entry['type'], (array) $dyndns_split_domain_types, true)) {
			$host .= ".{$entry['domainname']}";
		}
		$add($entry, $entry['type'], $host, (string) ($entry['id'] ?? ''));
	}
	foreach (entries('dnsupdates/dnsupdate') as $entry) {
		$add($entry, '_rfc2136_', (string) $entry['host'], "_{$entry['server']}");
	}
	return $names;
}

function is_public(string $address): bool {
	return filter_var($address, FILTER_VALIDATE_IP, FILTER_FLAG_NO_PRIV_RANGE | FILTER_FLAG_NO_RES_RANGE) !== false
		&& !preg_match('/^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\./', $address);
}

function leases(): array {
	$leases = [];
	// The names must not be looked up over DNS, which can take long.
	foreach (system_get_dhcpleases(false)['lease'] as $lease) {
		$fixed = ($lease['type'] ?? '') === gettext('static');
		if (empty($lease['ip']) || !$fixed && ($lease['act'] ?? '') !== gettext('active')) {
			continue;
		}
		$leases[] = [
			'address' => $lease['ip'], 'hardware' => strtolower($lease['mac'] ?? ''), 'fixed' => $fixed,
			'name' => (string) ($lease['hostname'] ?? ''), 'note' => (string) ($lease['descr'] ?? ''),
			'online' => !in_array($lease['online'] ?? '', ['', gettext('idle/offline')], true),
		];
	}
	return array_slice($leases, 0, MOST_LEASES);
}

function services(): array {
	// Otherwise newer versions would add missing gateways to the configuration here.
	$GLOBALS['GatewaysCache'] = return_gateways_array(true, true, true);
	$services = [];
	foreach (get_services() as $service) {
		if (!empty($service['name'])) {
			$services[] = [
				'name' => (string) $service['name'], 'description' => html_entity_decode(strip_tags((string) ($service['description'] ?? ''))),
				'enabled' => is_enabled((string) $service['name']), 'running' => (bool) ($service['status'] ?? get_service_status($service)),
			];
		}
	}
	return $services;
}

/**
 * pfSense takes the service of a package as enabled when it does not know better.
 * This looks where the package keeps its switch. Without one it counts as turned
 * off, because nobody needs a message about something that was never turned on.
 */
function is_enabled(string $name): bool {
	if (!in_array($name, array_column(entries('installedpackages/service'), 'name'), true)) {
		return is_service_enabled($name);
	}
	$is_on = fn(string $path) => config_get_path("installedpackages/$path") === 'on';
	$has_active = fn(string $path) => in_array('on', array_column(entries("installedpackages/$path"), 'enable'), true);
	return match ($name) {
		// An empty value means on. With a shared address it only runs on the firewall that has it at the moment.
		'haproxy' => !in_array(config_get_path('installedpackages/haproxy/enable'), [null, false], true)
			&& !config_get_path('installedpackages/haproxy/carpdev'),
		'nut' => !in_array(config_get_path('installedpackages/nut/config/0/type'), [null, '', 'disabled'], true),
		'squid' => $is_on('squid/config/0/enable_squid'),
		'suricata' => $has_active('suricata/rule'),
		'snort' => $has_active('snortglobal/rule'),
		default => $is_on("$name/config/0/enable"),
	};
}

function vpn(): array {
	$tunnels = [];
	$openvpn = fn(array $entry) => preg_replace('/ (UDP|TCP)\d?[^ ]*$/i', '', (string) $entry['name']);
	foreach (openvpn_get_active_servers() as $server) {
		$people = [];
		foreach ($server['conns'] as $person) {
			if ($person['common_name'] !== '[error]') {
				$people[] = [
					'name' => (string) (($person['user_name'] ?? '') ?: $person['common_name']), 'from' => (string) $person['remote_host'],
					'address' => (string) $person['virtual_addr'], 'since' => (int) ($person['connect_time_unix'] ?? 0), 'connected' => true,
					'received' => (float) $person['bytes_recv'], 'sent' => (float) $person['bytes_sent'],
				];
			}
		}
		$tunnels[] = ['kind' => 'OpenVPN', 'name' => $openvpn($server), 'serves' => true, 'peers' => $people];
	}
	$single = fn(array $end) => [
		'name' => '', 'from' => (string) $end['remote_host'], 'address' => (string) $end['virtual_addr'],
		'since' => (int) strtotime((string) $end['connect_time']), 'connected' => true,
		'received' => (float) ($end['bytes_recv'] ?? 0), 'sent' => (float) ($end['bytes_sent'] ?? 0),
	];
	foreach (['client' => openvpn_get_active_clients(), 'server' => openvpn_get_active_servers('p2p')] as $role => $ends) {
		foreach ($ends as $end) {
			$connected = ($end['state'] ?? '') === 'CONNECTED';
			$tunnels[] = ['kind' => 'OpenVPN', 'name' => $openvpn($end), 'serves' => $role === 'server', 'peers' => $connected ? [$single($end)] : []];
		}
	}
	return array_merge($tunnels, wireguard());
}

function wireguard(): array {
	$program = current(array_filter(['/usr/bin/wg', '/usr/local/bin/wg'], 'is_executable'));
	if (!$program) {
		return [];
	}
	$names = array_column(entries('installedpackages/wireguard/peers/item'), 'descr', 'publickey');
	$titles = array_column(entries('installedpackages/wireguard/tunnels/item'), 'descr', 'name');
	$tunnels = [];
	exec("$program show all dump 2>/dev/null", $lines);
	foreach ($lines as $line) {
		$fields = explode("\t", $line);
		$tunnel = $fields[0];
		$tunnels[$tunnel] ??= ['kind' => 'WireGuard', 'name' => (string) (($titles[$tunnel] ?? '') ?: $tunnel), 'serves' => true, 'peers' => []];
		// The other lines hold the private key of the tunnel. Nothing of it is used.
		if (count($fields) === 9) {
			[, $key, , $endpoint, $networks, $handshake, $received, $sent] = $fields;
			$tunnels[$tunnel]['peers'][] = [
				'name' => (string) (($names[$key] ?? '') ?: substr($key, 0, 8)), 'from' => $endpoint === '(none)' ? '' : $endpoint,
				'address' => strtok($networks, ','), 'since' => 0, 'seen' => (int) $handshake,
				'connected' => time() - (int) $handshake < 185, 'received' => (float) $received, 'sent' => (float) $sent,
			];
		}
	}
	return array_values($tunnels);
}

function temperatures(): array {
	exec('/sbin/sysctl -i dev.cpu hw.acpi.thermal dev.pchtherm 2>/dev/null', $lines);
	$found = [];
	foreach ($lines as $line) {
		if (preg_match('/^([\w.]+\.temperature): (-?[\d.]+)C$/', $line, $match) && $match[2] > 0) {
			$found[] = ['sensor' => $match[1], 'value' => (float) $match[2]];
		}
	}
	return $found;
}

/** Battery backups, as the package Network UPS Tools (NUT) tells about them. */
function ups(): array {
	$program = '/usr/local/bin/upsc';
	if (!is_executable($program)) {
		return [];
	}
	exec("$program -l 2>/dev/null", $names, $code);
	if ($code !== 0) {
		throw new RuntimeException('NUT does not answer');
	}
	$found = [];
	foreach ($names as $name) {
		$lines = $values = [];
		exec("$program " . escapeshellarg($name) . ' 2>/dev/null', $lines);
		foreach ($lines as $line) {
			// The serial number and the settings of the driver stay here.
			if (preg_match('/^((?:battery|input|output|ups)\.[\w.]+|device\.(?:mfr|model)): (.*)$/', $line, $match) && !str_contains($match[1], 'serial')) {
				$values[$match[1]] = trim($match[2]);
			}
		}
		$found[] = ['name' => $name, 'values' => (object) $values];
	}
	return $found;
}

/** Whether the last stop was a proper shutdown. File systems of the kind UFS tell it. */
function start(): array {
	$text = (string) @file_get_contents('/var/log/dmesg.boot');
	// Messages of earlier starts can still be there.
	$last = substr($text, (int) strrpos($text, 'Copyright (c) 1992-'));
	return ['unclean' => str_contains($last, 'was not properly dismounted')];
}

/** What pfSense itself found out about a new version. Nothing is asked from the internet here. */
function update(): array {
	$file = g_get('version_cache_file');
	if (!is_file("$file.rc")) {
		return ['checked' => 0, 'version' => ''];
	}
	$isNew = trim((string) file_get_contents("$file.rc")) === '2';
	return ['checked' => filemtime("$file.rc"), 'version' => $isNew ? strtok(trim((string) file_get_contents($file)), ' ') : ''];
}

function notices(): array {
	global $notice_path;
	$notices = [];
	$queue = is_file($notice_path) ? @unserialize(file_get_contents($notice_path), ['allowed_classes' => false]) : [];
	foreach (is_array($queue) ? $queue : [] as $time => $notice) {
		$notices[] = ['time' => (int) $time, 'text' => substr(trim(html_entity_decode(strip_tags((string) $notice['notice']))), 0, LONGEST_LINE)];
	}
	return array_slice($notices, -10);
}

/** The names of the rules by the number that the firewall log mentions. */
function rules(): array {
	$rules = [];
	foreach (@file('/tmp/rules.debug') ?: [] as $line) {
		if (preg_match('/\b(?:ridentifier|tracker) (\d+)/', $line, $number) && preg_match_all('/\blabel "([^"]*)"/', $line, $labels)) {
			$names = array_values(array_filter($labels[1], fn($label) => !preg_match('/^(id|tags|gw):/', $label)));
			$rules[$number[1]] ??= trim((string) preg_replace('/^(USER_RULE|descr)\b:?/', '', $names[0] ?? ''));
		}
	}
	return array_map(fn($number, $name) => ['id' => (string) $number, 'name' => $name], array_keys($rules), $rules);
}

/* The part that keeps running. It needs nothing of pfSense but the log files. */

function follow(): never {
	$answer = send([]);
	for ($retry = 5; $answer === null; $retry = min(LONGEST_RETRY, $retry * 2)) {
		sleep($retry);
		$answer = send([]);
	}
	$files = array_values(array_filter(array_map(fn($name) => "/var/log/$name.log", LOGS), 'is_file'));
	$begun = time();
	$ends = array_combine($files, array_map('last_time', $files));
	$file = '';
	$tail = proc_open(['/usr/bin/tail', '-n', (string) LOOK_BACK, '-F', ...$files], [1 => ['pipe', 'w'], 2 => ['file', '/dev/null', 'w']], $pipes);
	if (!$tail) {
		exit(1);
	}
	stream_set_blocking($pipes[1], false);

	// The rest of the last second that MagiRack knows is left out rather than sent twice.
	$first = (intdiv($answer['known'], 1000000) + 1) * 1000000;
	$waiting = [];
	$rest = '';
	$state = $reading = null;
	$text = '';
	$started = $sentAt = $pause = 0;
	$every = STATE_EVERY;
	$hurry = false;
	while (true) {
		$now = time();
		if (!$reading && ($hurry || $now - $started >= $every)) {
			$reading = proc_open([PHP_BINARY, '-q', __FILE__, 'state'], [1 => ['pipe', 'w'], 2 => ['file', '/dev/null', 'w']], $output);
			$started = $now;
			$hurry = false;
			$text = '';
			if ($reading) {
				stream_set_blocking($output[1], false);
			}
		}
		$ready = $reading ? [$pipes[1], $output[1]] : [$pipes[1]];
		$none = null;
		if (stream_select($ready, $none, $none, 1) === false) {
			exit(1);
		}

		$rest .= stream_get_contents($pipes[1]);
		if (feof($pipes[1])) {
			// It is started again.
			exit(1);
		}
		$lines = explode("\n", $rest);
		$rest = array_pop($lines);
		foreach ($lines as $line) {
			if (preg_match('/^==> (.+) <==$/', $line, $match)) {
				$file = $match[1];
				continue;
			}
			$end = $now - $begun < LOOK_BACK_TIME ? $ends[$file] ?? null : null;
			$entry = parse($line, $end ?? $now + 86400);
			if ($entry && $end !== null && intdiv($entry[0], 1000000) >= $end) {
				// Everything after this line is new.
				$ends[$file] = null;
			}
			if ($entry && $entry[0] >= $first) {
				$waiting[] = $entry;
				// The UPS went on battery or came back. MagiRack should know it at once.
				$hurry = $hurry || $entry[2] === 'upsmon' && $now - intdiv($entry[0], 1000000) < 60;
			}
		}
		$waiting = array_slice($waiting, -MOST_WAITING);

		if ($reading) {
			$text .= stream_get_contents($output[1]);
			$ended = feof($output[1]);
			if ($ended || $now - $started > STATE_PATIENCE) {
				fclose($output[1]);
				if (!$ended) {
					proc_terminate($reading, 9);
				}
				proc_close($reading);
				$reading = null;
				$state = json_decode($text, true) ?: ['problems' => ['state: ' . ($ended ? 'no answer' : 'it took too long')]];
				$every = on_battery($state) ? STATE_EVERY_ON_BATTERY : STATE_EVERY;
			}
		}

		// After a start there is a lot to send, which needs no breaks.
		$break = count($waiting) > MOST_AT_ONCE ? 0 : SEND_EVERY;
		if ($now - $sentAt >= max($break, $pause) && ($waiting || $state)) {
			// Lines of different files come one file after the other at first.
			usort($waiting, fn($a, $b) => $a[0] <=> $b[0]);
			$part = array_slice($waiting, 0, MOST_AT_ONCE);
			$answer = send(['log' => $part] + ($state ? ['state' => $state] : []));
			$sentAt = time();
			$pause = $answer ? 0 : min(LONGEST_RETRY, max(5, $pause * 2));
			if ($answer) {
				array_splice($waiting, 0, count($part));
				$state = null;
				if ($answer['stateless'] && !$reading) {
					// MagiRack was started again and should not wait for the next state.
					$started = 0;
				}
			}
		}
	}
}

function on_battery(array $state): bool {
	$flags = array_map(fn($ups) => explode(' ', $ups['values']['ups.status'] ?? ''), $state['ups'] ?? []);
	return in_array('OB', array_merge(...$flags), true);
}

/** Returns the time of the last line of a log, or null when it has none. */
function last_time(string $file): ?int {
	exec('/usr/bin/tail -n 20 ' . escapeshellarg($file), $lines);
	$entries = array_filter(array_map(fn($line) => parse($line, filemtime($file) + 60), $lines));
	return $entries ? intdiv(end($entries)[0], 1000000) : null;
}

/**
 * Returns the time in microseconds, the level or null, the program and the text.
 *
 * Most lines have no year. They get the last one in which they are not newer
 * than the limit. A log can be old when the owner has turned it off.
 */
function parse(string $line, int $limit): ?array {
	static $number = 0, $zone = null, $zoneAt = 0;
	if (time() - $zoneAt > 600) {
		$zone = new DateTimeZone(trim((string) shell_exec('/bin/date +%z')) ?: 'UTC');
		$zoneAt = time();
	}
	$level = null;
	if (preg_match('/^<(\d+)>\d* ?(\S+) \S+ (\S+) \S+ \S+ (?:-|\[.*?\]) ?(.*)$/', $line, $match)) {
		[, $priority, $time, $program, $text] = $match;
		$level = $priority % 8;
		$moment = strtotime($time);
	} elseif (preg_match('/^(\w{3} [ \d]\d [\d:]{8}) \S+ ([^\s:\[]+)(?:\[[^\]]*\])?: (.*)$/', $line, $match)) {
		[, $time, $program, $text] = $match;
		$moment = DateTime::createFromFormat('M j H:i:s', preg_replace('/ +/', ' ', $time), $zone);
		while ($moment && $moment->getTimestamp() > $limit) {
			$moment->modify('-1 year');
		}
		$moment = $moment ? $moment->getTimestamp() : false;
	} else {
		return null;
	}
	if (!$moment || trim($text) === '') {
		return null;
	}
	// The logs only know the second. The number keeps the lines in their order.
	return [$moment * 1000000 + $number++ % 1000000, $level, basename($program), substr(trim($text), 0, LONGEST_LINE)];
}

/** Returns the time of the newest line that MagiRack knows and whether it has no state, or null when it does not answer. */
function send(array $report): ?array {
	$plain = json_encode(['version' => VERSION, 'sent' => (int) (microtime(true) * 1000)] + $report, JSON_INVALID_UTF8_SUBSTITUTE);
	$start = random_bytes(12);
	$secret = openssl_encrypt(gzencode($plain), 'aes-256-gcm', base64_decode(KEY), OPENSSL_RAW_DATA, $start, $tag);
	$answer = @file_get_contents(ADDRESS . '/api/firewall/report', false, stream_context_create([
		'http' => ['method' => 'POST', 'header' => 'Content-Type: application/octet-stream', 'content' => $start . $secret . $tag, 'timeout' => TIMEOUT],
		// The report is encrypted already, so a certificate that MagiRack made itself is fine.
		'ssl' => ['verify_peer' => false, 'verify_peer_name' => false],
	]));
	$answer = $answer === false ? null : json_decode($answer, true);
	return isset($answer['known']) ? ['known' => (int) $answer['known'], 'stateless' => !empty($answer['stateless'])] : null;
}
