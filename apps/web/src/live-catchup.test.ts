import {describe,it,expect} from "vitest";
import {LiveCatchup} from "./live-catchup";
describe("local live catch-up retry budget",()=>{
 it("allows one immediate reload, backs off, and caps repeated attempts",()=>{
  const retry=new LiveCatchup();
  expect(retry.request(0)).toBe(true);
  expect(retry.request(100)).toBe(false);
  expect(retry.request(999)).toBe(false);
  expect(retry.request(1000)).toBe(true);
  expect(retry.request(2999)).toBe(false);
  expect(retry.request(3000)).toBe(true);
  expect(retry.request(7000)).toBe(true);
  expect(retry.request(15000)).toBe(true);
  expect(retry.request(23000)).toBe(true);
 });
 it("starts fresh after successful synchronization",()=>{
  const retry=new LiveCatchup();
  retry.request(100);retry.reset();
  expect(retry.request(101)).toBe(true);
  expect(retry.request(NaN)).toBe(false);
 });
});
