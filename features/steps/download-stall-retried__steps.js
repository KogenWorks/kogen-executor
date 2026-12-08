const {When, Then} = require('@cucumber/cucumber');
const assert = require('assert/strict');
const {run, checks} = require('./download-stall-retried__driver.js');

When('download-stall-retried: I install the runtime through the adapter against a server that {string}', {timeout: 120000}, function (description) {
  this.stallReport = run(description);
});
Then('download-stall-retried: the server saw exactly {int} binary request(s)', function (n) { checks.requests(this.stallReport, n); });
Then('download-stall-retried: stderr has exactly {int} {string} line(s)', function (n, text) {
  assert.equal(text, 'retry after pause');
  checks.retries(this.stallReport, n);
});
Then('download-stall-retried: the install succeeds', function () { checks.succeeded(this.stallReport); });
Then('download-stall-retried: the install fails', function () { checks.failed(this.stallReport); });
Then('download-stall-retried: the error contains {string}', function (text) { checks.contains(this.stallReport, text); });
Then('download-stall-retried: the error does not contain {string}', function (text) { checks.lacks(this.stallReport, text); });
Then('download-stall-retried: the error names the binary URL', function () { checks.names(this.stallReport); });
Then('download-stall-retried: the error is a context cancellation or deadline failure', function () { checks.context(this.stallReport); });
Then('download-stall-retried: the install returned before the retry pause ended', function () { checks.prompt(this.stallReport); });
