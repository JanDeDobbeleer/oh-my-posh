/**
 * Docusaurus moves everything two or more pages share into one `common` chunk. The segment previews
 * and the config editor are shared by the docs pages and weigh over a megabyte, which every page
 * needing some small shared helper, the homepage included, would then download as well.
 */
module.exports = function chunksPlugin() {
  return {
    name: 'oh-my-posh-chunks',

    configureWebpack(_config, isServer) {
      if (isServer) {
        return {};
      }

      return {
        optimization: {
          splitChunks: {
            cacheGroups: {
              previews: {
                test: /[\\/]generated[\\/]segment-previews\.json$/,
                name: 'previews',
                enforce: true,
                priority: 50,
              },
              editor: {
                test: /[\\/](node_modules[\\/](@codemirror|@lezer|codemirror|yaml|smol-toml)|components[\\/]ConfigEditor)[\\/]/,
                name: 'editor',
                enforce: true,
                priority: 50,
              },
            },
          },
        },
      };
    },
  };
};
