/** Undoes everything the setup commands did on a server. An account that is still in use cannot be deleted. */
export const REMOVE_PROGRAM = `pkill -u magirack; pkill -u magirack-control; sleep 2
userdel magirack; userdel magirack-control
rm -f /usr/local/sbin/magirack-report /usr/local/sbin/magirack-control /etc/sudoers.d/magirack /etc/sudoers.d/magirack-control
rm -rf /var/lib/magirack-report /var/lib/magirack-control`
