import { test } from "node:test";
import assert from "node:assert/strict";
import { coPaymentColumns, coPaymentValue, prepareCoPaymentRows } from "../../src/components/reports/coPaymentsData";
test("co-payment columns include all requested dimensions and preserve financial blanks", () => {
  assert.equal(coPaymentColumns.length, 18);
  assert.ok(coPaymentColumns.some(([key]) => key === "receipt_number"));
  assert.equal(coPaymentValue("receipt_number", "000123"), "000123");
  assert.equal(coPaymentValue("co_payment", 1250.5), "1,250.50");
  assert.equal(coPaymentValue("co_payment", 0), "0.00");
  assert.equal(coPaymentValue("payment_method", null), "");
  assert.equal(coPaymentValue("cover_period", "QUARTERLY"), "Quarterly");
  assert.deepEqual(prepareCoPaymentRows([], [], ""), []);
});
