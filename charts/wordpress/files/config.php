// The pod's name inside the cluster, for what runs without a request, such as wp-cron.
$_SERVER['HTTP_HOST'] ??= getenv('SITE_HOST');
if ($site = getenv('SITE_URL')) {
    define('WP_HOME', $site);
} else {
    $name = preg_match('/^[A-Za-z0-9.:\[\]-]+$/', $_SERVER['HTTP_HOST']) ? $_SERVER['HTTP_HOST'] : getenv('SITE_HOST');
    define('WP_HOME', (($_SERVER['HTTPS'] ?? '') === 'on' ? 'https://' : 'http://') . $name);
}
define('WP_SITEURL', WP_HOME);
define('WP_MEMORY_LIMIT', getenv('PHP_MEMORY_LIMIT'));
// The container cron runs it.
define('DISABLE_WP_CRON', true);
if (getenv('SITE_OFFLINE') === 'true') {
    define('WP_HTTP_BLOCK_EXTERNAL', true);
    define('AUTOMATIC_UPDATER_DISABLED', true);
}
