import { test } from "node:test";
import assert from "node:assert/strict";
import type { PremiumPaymentRow } from "../../src/api/reports/premiumPayments";
import { aggregatePremiumRows, paymentStatusTone, preparePremiumRows, premiumValue, sortPremiumRowsByStatus } from "../../src/components/reports/premiumPaymentsData";
const units = [{id:1,org_unit_name:"Region",hierarchy_level:2,parent_id:null},{id:2,org_unit_name:"District",hierarchy_level:3,parent_id:1},{id:3,org_unit_name:"Facility",hierarchy_level:6,parent_id:2}];
const base: PremiumPaymentRow = {invoice_id:1,payment_id:1,member_id:1,member_number:"M1",age:26,sex:"male",household_id:"SCH-000001",household_size:2,household_payment:100,premium_paid:50,balance:null,payment_status:"Paid",scheme:"Scheme",unit_id:3,group_name:"Group",facility_name:"Facility",facility_type:"III",facility_category:"PNFP",bureau:"UCMB",date:"2026-02-02",cover_start:"2026-01-01",cover_end:"2026-03-31",cover_period:"QUARTERLY",payment_method:"CASH"};
test("premium groups sum allocated amounts without multiplying household receipts", () => {
 const rows = preparePremiumRows([base,{...base,member_id:2,sex:"female"},{...base,payment_id:2,household_payment:200,premium_paid:100},{...base,member_id:2,sex:"female",payment_id:2,household_payment:200,premium_paid:100}],units,"1","payments");
 assert.deepEqual(aggregatePremiumRows(rows,["household_id"]),[["SCH-000001",2,2,300]]);
 assert.deepEqual(aggregatePremiumRows(rows,["sex","payment_method"]),[["M","CASH",1,2,150],["F","CASH",1,2,150]]);
 assert.equal(rows[0].district,"District");assert.equal(rows[0].region,"Region");
});
test("premium filters retain unpaid rows only when requested and honor geography", () => {
 const rows=[base,{...base,payment_id:null,household_payment:0,premium_paid:0,payment_status:"Overdue"}];
 assert.equal(preparePremiumRows(rows,units,"","payments").length,1);
 assert.equal(preparePremiumRows(rows,units,"","Overdue")[0].premium_paid,0);
 assert.equal(preparePremiumRows(rows,units,"99","").length,0);
 assert.equal(preparePremiumRows(rows,units,"","").length,2);
});
test("premium formats preserve blanks, dates, cover periods, methods and zero amounts", () => {
 assert.equal(premiumValue("balance", 30), "30.00");
 assert.equal(premiumValue("balance", null), "");
 assert.equal(premiumValue("date","2026-02-02"),"02-02-2026");assert.equal(premiumValue("age",null),"");
 assert.equal(premiumValue("premium_paid",0),"0.00");assert.equal(premiumValue("cover_period","SEMI_ANNUALLY"),"Semi-annual");
 assert.equal(premiumValue("payment_method","MOBILE_MONEY"),"Mobile Money");assert.equal(premiumValue("payment_method","VISA"),"VISA");
});
test("premium payment statuses map to their colour tones", () => {
 assert.equal(paymentStatusTone("Paid"), "paid");
 assert.equal(paymentStatusTone("Partial"), "partial");
 assert.equal(paymentStatusTone("Unpaid"), "unpaid");
 assert.equal(paymentStatusTone("Overdue"), "overdue");
 assert.equal(paymentStatusTone("Waived/free"), "waived");
 assert.equal(paymentStatusTone("Unknown"), "");
});
test("premium rows sort by the status order, not alphabetically", () => {
 const rows = [["Ada","Paid"],["Brian","Partial"],["Cara","Overdue"],["Dan","Unpaid"],["Eve","Waived/free"]];
 assert.deepEqual(sortPremiumRowsByStatus(rows,1,"ASC").map(row => row[1]), ["Overdue","Unpaid","Partial","Paid","Waived/free"]);
 assert.deepEqual(sortPremiumRowsByStatus(rows,1,"DESC").map(row => row[1]), ["Waived/free","Paid","Partial","Unpaid","Overdue"]);
 assert.equal(sortPremiumRowsByStatus(rows,-1,"ASC"), rows, "no status column leaves order unchanged");
});
