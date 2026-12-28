<?php
// Makes the site and its administrator at the first install, so that no visitor finds WordPress's
// own install page and makes the site theirs. A site that is there already is left as it is.
error_reporting(E_ALL & ~E_DEPRECATED);

// A database that starts beside the site takes longer.
[$host, $port] = explode(':', getenv('WORDPRESS_DB_HOST'));
mysqli_report(MYSQLI_REPORT_OFF);
for ($try = 0; ; $try++) {
    $db = @mysqli_connect($host, getenv('WORDPRESS_DB_USER'), getenv('WORDPRESS_DB_PASSWORD'),
        getenv('WORDPRESS_DB_NAME'), (int) $port);
    if ($db) {
        mysqli_close($db);
        break;
    }
    if ($try >= 150) {
        fwrite(STDERR, 'the database does not answer: ' . mysqli_connect_error() . "\n");
        exit(1);
    }
    sleep(2);
}

define('WP_INSTALLING', true);
require '/var/www/html/wp-load.php';

// The mail that tells the administrator of the new site: there is no mail server.
function wp_new_blog_notification($title, $url, $user, $password) {}

require ABSPATH . 'wp-admin/includes/upgrade.php';
if (is_blog_installed()) {
    echo "the site is there\n";
    exit(0);
}
$made = wp_install(getenv('SITE_TITLE'), getenv('ADMIN_USERNAME'), getenv('ADMIN_EMAIL'), true, '',
    getenv('ADMIN_PASSWORD'));
if (is_wp_error($made) || !is_blog_installed()) {
    fwrite(STDERR, "WordPress did not install\n");
    exit(1);
}
// Addresses with a post's name, which nginx.conf serves. WordPress tries them over HTTP before it
// takes them, and there is no web server yet.
$wp_rewrite->set_permalink_structure('/%year%/%monthnum%/%day%/%postname%/');
$wp_rewrite->flush_rules(false);
echo "made the site\n";
