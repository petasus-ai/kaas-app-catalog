# After the tables are there, at each start of the pod: the first administrator and the first settings,
# once, and the address of the values.
unless Setting.get('system_init_done')
  UserInfo.current_user_id = 1
  User.create_or_update(
    login:     ENV.fetch('ADMIN_EMAIL'),
    email:     ENV.fetch('ADMIN_EMAIL'),
    password:  ENV.fetch('ADMIN_PASSWORD'),
    firstname: ENV.fetch('ADMIN_FIRSTNAME'),
    lastname:  ENV.fetch('ADMIN_LASTNAME'),
    roles:     Role.where(name: %w[Agent Admin]),
    groups:    Group.all,
    active:    true,
  )
  Setting.set('locale_default', ENV.fetch('LOCALE'))
  Setting.set('timezone_default', ENV.fetch('TZ'))
  if ENV['MAKERS_SERVICES'] != 'true'
    %w[image_backend geo_ip_backend geo_location_backend geo_calendar_backend].each { |name| Setting.set(name, '') }
  end
  Setting.set('system_init_done', true)
  puts 'The first administrator is made.'
end

url = URI.parse(ENV.fetch('ZAMMAD_URL'))
fqdn = url.port == url.default_port ? url.host : "#{url.host}:#{url.port}"
Setting.set('http_type', url.scheme) if Setting.get('http_type') != url.scheme
Setting.set('fqdn', fqdn) if Setting.get('fqdn') != fqdn
