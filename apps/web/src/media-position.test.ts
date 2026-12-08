import {describe,it,expect} from "vitest";
import {mediaPositionMs} from "./domain";
describe("host media position at content end",()=>{
 it("clips encoder padding to the catalog duration",()=>{
  expect(mediaPositionMs(180.021333,180000)).toBe(180000);
  expect(mediaPositionMs(120.04,120000)).toBe(120000);
  expect(mediaPositionMs(179.5,180000)).toBe(179500);
 });
 it("keeps live positions unbounded and rejects nonfinite browser values",()=>{
  expect(mediaPositionMs(180.021333)).toBe(180021);
  expect(mediaPositionMs(-1,120000)).toBe(0);
  expect(mediaPositionMs(NaN,120000)).toBe(0);
 });
});
