'use strict';

function getGiteaApiUrl(config) {
  return `${config.baseUrl}/api/v1/`;
}

exports.getGiteaApiUrl = getGiteaApiUrl;
