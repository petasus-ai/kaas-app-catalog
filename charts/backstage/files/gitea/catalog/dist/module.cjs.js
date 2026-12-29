'use strict';

var backendPluginApi = require('@backstage/backend-plugin-api');
var pluginCatalogNode = require('@backstage/plugin-catalog-node');
var GiteaEntityProvider = require('./providers/GiteaEntityProvider.cjs.js');

const catalogModuleGitea = backendPluginApi.createBackendModule({
  pluginId: "catalog",
  moduleId: "gitea",
  register(reg) {
    reg.registerInit({
      deps: {
        catalog: pluginCatalogNode.catalogProcessingExtensionPoint,
        config: backendPluginApi.coreServices.rootConfig,
        logger: backendPluginApi.coreServices.logger,
        scheduler: backendPluginApi.coreServices.scheduler
      },
      async init({ catalog, config, logger, scheduler }) {
        const providers = GiteaEntityProvider.GiteaEntityProvider.fromConfig(config, {
          logger,
          scheduler
        });
        catalog.addEntityProvider(providers);
      }
    });
  }
});

exports.catalogModuleGitea = catalogModuleGitea;
