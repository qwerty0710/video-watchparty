import http from 'k6/http';
import { check, sleep } from 'k6';
export const options = { vus: 2, duration: '10s', thresholds: { checks: ['rate>0.99'], http_req_failed: ['rate<0.01'] } };
export default function () {
 const response = http.get(`${__ENV.BASE_URL || 'http://localhost:8080'}/health/ready`);
 check(response, { 'gateway ready': r => r.status === 200 });
 sleep(0.5);
}
