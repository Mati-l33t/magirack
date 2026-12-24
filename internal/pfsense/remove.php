exec('/usr/local/etc/rc.d/magirack_report.sh stop');
@unlink('/usr/local/etc/rc.d/magirack_report.sh');
@unlink('/usr/local/sbin/magirack-report');
echo 'The program is removed.';
