<?php
// The chart's settings, over config.php's, which the installer writes beside this file. The passwords
// are in the environment alone.
$CONFIG = json_decode(file_get_contents('/setup/settings.json'), true, 32, JSON_THROW_ON_ERROR);
$CONFIG['dbpassword'] = getenv('DATABASE_PASSWORD');
if (isset($CONFIG['redis'])) {
    $CONFIG['redis']['password'] = (string) getenv('CACHE_PASSWORD');
}
if (isset($CONFIG['objectstore'])) {
    $CONFIG['objectstore']['arguments']['key'] = getenv('S3_ACCESS_KEY');
    $CONFIG['objectstore']['arguments']['secret'] = getenv('S3_SECRET_KEY');
}
// Inside the cluster it is HTTP, whatever it is outside. Collabora signs the address it calls, and
// Nextcloud checks the signature with the address it takes for its own.
if (isset($CONFIG['overwriteprotocol']) && 'http://' . ($_SERVER['HTTP_HOST'] ?? '') === getenv('CLUSTER_URL')) {
    $CONFIG['overwriteprotocol'] = 'http';
}
