'use strict';

var node_crypto = require('node:crypto');
var errors = require('@backstage/errors');
var pluginCatalogNode = require('@backstage/plugin-catalog-node');
var integration = require('@backstage/integration');
var core = require('./core.cjs.js');
var config = require('./config.cjs.js');

class GiteaEntityProvider {
  config;
  integration;
  logger;
  scheduleFn;
  connection;
  static fromConfig(configRoot, options) {
    if (!options.schedule && !options.scheduler) {
      throw new Error("Either schedule or scheduler must be provided.");
    }
    const providerConfigs = config.readGiteaConfigs(configRoot);
    const integrations = integration.ScmIntegrations.fromConfig(configRoot).gitea;
    const providers = [];
    providerConfigs.forEach((providerConfig) => {
      const integration = integrations.byHost(providerConfig.host);
      if (!integration) {
        throw new errors.InputError(
          `No Gitea integration found that matches host ${providerConfig.host}`
        );
      }
      if (!options.schedule && !providerConfig.schedule) {
        throw new Error(
          `No schedule provided neither via code nor config for Gitea-provider:${providerConfig.id}.`
        );
      }
      const taskRunner = options.schedule ?? options.scheduler.createScheduledTaskRunner(providerConfig.schedule);
      providers.push(
        new GiteaEntityProvider(
          providerConfig,
          integration,
          options.logger,
          taskRunner
        )
      );
    });
    return providers;
  }
  constructor(config, integration, logger, taskRunner) {
    this.config = config;
    this.integration = integration;
    this.logger = logger.child({
      target: this.getProviderName()
    });
    this.scheduleFn = this.createScheduleFn(taskRunner);
  }
  getProviderName() {
    return `gitea-provider:${this.config.id}`;
  }
  async connect(connection) {
    this.connection = connection;
    await this.scheduleFn();
  }
  async parseGiteaJsonResponse(response) {
    if (!response.ok) {
      throw new Error(
        `Failed to fetch Gitea repositories, status: ${response.status}`
      );
    }
    try {
      return await response.json();
    } catch (error) {
      throw new Error(`Failed to parse Gitea API response: ${error}`);
    }
  }
  createScheduleFn(taskRunner) {
    return async () => {
      const taskId = `${this.getProviderName()}:refresh`;
      return taskRunner.run({
        id: taskId,
        fn: async () => {
          const logger = this.logger.child({
            class: GiteaEntityProvider.prototype.constructor.name,
            taskId,
            taskInstanceId: node_crypto.randomUUID()
          });
          try {
            await this.refresh(logger);
          } catch (error) {
            logger.error(
              `${this.getProviderName()} refresh failed, ${error}`,
              error
            );
          }
        }
      });
    };
  }
  async refresh(logger) {
    if (!this.connection) {
      throw new Error("Gitea discovery connection not initialized");
    }
    let allRepos = [];
    try {
      const OrgRepoApiUrl = `${core.getGiteaApiUrl(this.integration.config)}orgs/${this.config.organization}/repos`;
      let page = 1;
      let hasMoreData = true;
      while (hasMoreData) {
        const url = `${OrgRepoApiUrl}?page=${page}`;
        const response = await fetch(url, {
          method: "GET",
          ...integration.getGiteaRequestOptions(this.integration.config)
        });
        if (!response.ok) {
          throw new Error(
            `Failed to fetch page ${page} of repos, status: ${response.status}`
          );
        }
        const projectsPage = await this.parseGiteaJsonResponse(
          response
        );
        if (!Array.isArray(projectsPage) || projectsPage.length === 0) {
          hasMoreData = false;
        } else {
          allRepos = allRepos.concat(projectsPage);
          page++;
        }
      }
    } catch (e) {
      throw new Error(
        `Failed to list Gitea projects for organization ${this.config.organization}, ${e}`
      );
    }
    const { default: pLimit } = await import('p-limit');
    const limit = pLimit(5);
    const validRepos = [];
    await Promise.all(
      allRepos.map(
        (repo) => limit(async () => {
          if (repo.empty) {
            logger.warn(`Repo ${repo.html_url} is empty, skipping`);
            return;
          }
          const contentsApiUrl = `${core.getGiteaApiUrl(
            this.integration.config
          )}repos/${this.config.organization}/${repo.name}/contents/${this.config.catalogPath}`;
          const res = await fetch(contentsApiUrl, {
            method: "GET",
            ...integration.getGiteaRequestOptions(this.integration.config)
          });
          if (res.ok) {
            validRepos.push(repo.html_url);
          } else {
            logger.warn(
              `Repo ${repo.html_url} does not contain a catalog-info.yaml file`
            );
            return;
          }
        })
      )
    );
    const locations = await Promise.all(
      validRepos.map((repo) => limit(() => this.createLocationSpec(repo)))
    );
    try {
      const providerName = this.getProviderName();
      const entities = locations.map((location) => ({
        locationKey: providerName,
        entity: pluginCatalogNode.locationSpecToLocationEntity({ location })
      }));
      await this.connection.applyMutation({
        type: "full",
        entities
      });
    } catch (e) {
      logger.error(`Failed to apply mutation: ${e}`);
    }
    logger.info(
      `Found ${locations.length} locations from ${allRepos.length} repos`
    );
  }
  async createLocationSpec(repo) {
    return {
      type: "url",
      target: `${repo}/src/branch/${this.config.branch}/${this.config.catalogPath}`
    };
  }
}

exports.GiteaEntityProvider = GiteaEntityProvider;
