'use strict';
// One socket request per real Promptfoo evaluation. The isolated fixture
// service shares one offline BPE tokenizer across concurrent subprocesses.
const net = require('node:net');
module.exports = class NativeProvider {
  constructor(options) {
    this.arm = options.config.arm;
  }
  id() {
    return 'pith-' + this.arm;
  }
  async callApi(prompt) {
    return new Promise((resolve, reject) => {
      const client = net.createConnection(process.env.PITH_EVAL_SOCKET);
      let response = '';
      client.on('connect', () => client.write(JSON.stringify({ id: prompt, arm: this.arm }) + '\n'));
      client.setEncoding('utf8');
      client.on('data', (chunk) => {
        response += chunk;
      });
      client.on('error', reject);
      client.on('end', () => resolve({ output: response.trim() }));
    });
  }
};
