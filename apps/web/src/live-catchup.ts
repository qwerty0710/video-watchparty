// Local decoder/manifest recovery never changes the party timeline.
export class LiveCatchup {
 private nextAttemptAt=0;
 private attempts=0;
 request(now:number) {
  if(!Number.isFinite(now) || now<this.nextAttemptAt)return false;
  this.nextAttemptAt=now+Math.min(8000,1000*2**Math.min(this.attempts++,3));
  return true;
 }
 reset() {this.nextAttemptAt=0;this.attempts=0;}
}
