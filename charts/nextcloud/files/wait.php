<?php
// Waits for the database and the cache, which may start beside Nextcloud.
$settings = json_decode(file_get_contents('/setup/settings.json'), true, 32, JSON_THROW_ON_ERROR);
[$host, $port] = explode(':', $settings['dbhost']);
$waits = ['the database' => fn () => new PDO("pgsql:host=$host;port=$port;dbname={$settings['dbname']}",
    $settings['dbuser'], getenv('DATABASE_PASSWORD'))];
if (isset($settings['redis'])) {
    $waits['the cache'] = function () use ($settings) {
        $cache = new Redis();
        $cache->connect($settings['redis']['host'], $settings['redis']['port'], 5);
        if (getenv('CACHE_PASSWORD')) {
            $cache->auth(getenv('CACHE_PASSWORD'));
        }
        $cache->ping();
    };
}
foreach ($waits as $what => $try) {
    for ($n = 0; ; $n++) {
        try {
            $try();
            break;
        } catch (Exception $e) {
            if ($n >= 150) {
                fwrite(STDERR, "$what does not answer: {$e->getMessage()}\n");
                exit(1);
            }
            sleep(2);
        }
    }
}
