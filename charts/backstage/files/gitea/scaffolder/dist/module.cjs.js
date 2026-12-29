'use strict';

var backendPluginApi = require('@backstage/backend-plugin-api');
var pluginScaffolderNode = require('@backstage/plugin-scaffolder-node');
var gitea = require('./actions/gitea.cjs.js');
var integration = require('@backstage/integration');

const giteaModule = backendPluginApi.createBackendModule({
  pluginId: "scaffolder",
  moduleId: "gitea",
  register({ registerInit }) {
    registerInit({
      deps: {
        scaffolder: pluginScaffolderNode.scaffolderActionsExtensionPoint,
        config: backendPluginApi.coreServices.rootConfig
      },
      async init({ scaffolder, config }) {
        const integrations = integration.ScmIntegrations.fromConfig(config);
        scaffolder.addActions(
          gitea.createPublishGiteaAction({
            integrations,
            config
          })
        );
      }
    });
  }
});

exports.giteaModule = giteaModule;
