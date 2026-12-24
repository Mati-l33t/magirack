/*
 * Installs a small program that sends the state and the logs of this firewall
 * to MagiRack. The program is below, so you can read what it does. Settings of
 * pfSense are not changed.
 */
$install = function (string $file, int $mode, string $text) {
	@unlink($file);
	touch($file);
	chmod($file, $mode);
	file_put_contents($file, str_replace("\r", '', $text) . "\n");
};

$install('/usr/local/sbin/magirack-report', 0700, <<<'END_OF_PROGRAM'
{{PROGRAM}}
END_OF_PROGRAM);

$install('/usr/local/etc/rc.d/magirack_report.sh', 0755, <<<'END_OF_STARTER'
#!/bin/sh
# Runs the program that reports to MagiRack. pfSense calls this when it starts.
pid=/var/run/magirack_report.pid
runs() { pgrep -F $pid daemon >/dev/null 2>&1; }
begin() { runs || /usr/sbin/daemon -f -R 10 -P $pid /usr/local/sbin/magirack-report; }
end() { runs && pkill -F $pid daemon; sleep 1; }
case "$1" in
start) begin ;;
stop) end ;;
restart) end; begin ;;
status) runs ;;
esac
END_OF_STARTER);

exec('/usr/local/etc/rc.d/magirack_report.sh restart');
exec('/usr/local/etc/rc.d/magirack_report.sh status', $output, $result);
echo $result === 0 ? 'Done. MagiRack shows the first values in a few seconds.' : 'The program did not start.';
