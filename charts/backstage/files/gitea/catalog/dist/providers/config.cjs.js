'use strict';

var backendPluginApi = require('@backstage/backend-plugin-api');

function readGiteaConfig(id, config) {
  const branch = config.getOptionalString("branch") ?? "main";
  const catalogPath = config.getOptionalString("catalogPath") ?? "catalog-info.yaml";
  const host = config.getString("host");
  const organization = config.getString("organization");
  const schedule = config.has("schedule") ? backendPluginApi.readSchedulerServiceTaskScheduleDefinitionFromConfig(
    config.getConfig("schedule")
  ) : void 0;
  return {
    branch,
    catalogPath,
    host,
    id,
    schedule,
    organization
  };
}
function readGiteaConfigs(config) {
  const configs = [];
  const providerConfigs = config.getOptionalConfig("catalog.providers.gitea");
  if (!providerConfigs) {
    return configs;
  }
  for (const id of providerConfigs.keys()) {
    configs.push(readGiteaConfig(id, providerConfigs.getConfig(id)));
  }
  return configs;
}

exports.readGiteaConfigs = readGiteaConfigs;
