# ConnectWise PSA FAQ (Developer Network)

Plain-text extract of the saved FAQ page. Navigation and account details removed.

 What API protocol does ConnectWise PSA utilize? How do I download ConnectWise PSA or access the Thick Client? Where
can I find the SDK? How do I obtain my cookie value? How do I authenticate to the ConnectWise PSA API? How do I format
my requests? What DateTimes are supported? Does ConnectWise PSA support Webhooks? Can I call to an external
application? How do I utilize Callbacks? What are the supported HTTP Methods? What is v4_6_release? Do I need to prefix
my URL with API? Error Message: SSL is required Does ConnectWise enforce rate-limiting on calls to the PSA APIs I'm
getting a SQL error that contains a "Foreign Key" or "Column does not belong to table" error message. How do I get
added to the API Release notes? Does the ConnectWise PSA API mirror the UI? How do I see which fields are required?
Which REST Client should I use? I'm getting a 404 error but I can access other endpoints. (I can't access the
/Finance/Invoices/ endpoint) I'm getting a 404 error but I know the endpoint exists. How do I get a test environment?
Why am I only getting 25 results when doing a GET? How do I add resources to a ticket or other record? I can't access
the university, how can I view the documentation on ConnectWise PSA screens? I'm getting an error regarding
deserialization (Cannot deserialize the current JSON array). SDK Error: The type or namespace name ConnectWiseDotNetSDK
could not be found
 These are the frequently asked questions pertaining to the ConnectWise PSA API.
 What API protocol does ConnectWise PSA utilize?
 The ConnectWise PSA API is based on the RESTful protocol.
 How do I download ConnectWise PSA or access the Thick Client?
 You can download the client from here .
 Where can I find the SDK?
 The SDK can be downloaded from our dedicated SDK page.
 How do I obtain my cookie value?
 We have a dedicated documentation page found here , that will allow you to view your ConnectWise PSA cookie value.
 How do I authenticate to the ConnectWise PSA API?
 The ConnectWise PSA REST API uses basic authentication and we have full documentation as well as examples here .
 How do I format my requests?
 We have a detailed guide on formatting requests that can be found here .
 What DateTimes are supported?
 The ConnectWise PSA APIs support ISO 8601 for DateTime formats with the exclusion of offsets in your request. Offsets
are handled by the system when a DateTime is converted to be visible to a ConnectWise PSA member. You must convert your
DateTimes to UTC without an offset. Returned DateTimes will be in this same format.
 Does ConnectWise PSA support Webhooks? Can I call to an external application?
 We offer webhooks and external calls through something we call Callbacks . These are subscription-based JSON payloads
for entities.
 How do I utilize Callbacks?
 The API allows for adding granular Callbacks through the /sytem/callbacks endpoint.
 What are the supported HTTP Methods?
 We support standard HTTP verbs in order to provide easy-to-understand errors and updates.
 What is v4_6_release?
 The v4_6_release version of a URL is the code base router. What this means is that when you specify v4_6_release, the
API calls will automatically route to the latest version of ConnectWise PSA. To bypass this routing in order to mimic
the SDK, you would use the Company Info URLs found on the formatting requests page.
 Do I need to prefix my URL with API?
 All cloud and hosted testing environments must use API- in-front of the URL as outlined on the formatting requests
page.
 Error Message: SSL is required
 If you are getting the error that SSL is required and you are connecting to the cloud, it means you are missing the
API- prefix outlined on Formatting Requests .
 Does ConnectWise enforce rate-limiting on calls to the PSA APIs
 To strengthen the stability, security, and performance of our APIs, reasonable rate limits are enforced. To learn
more, please see the rate limiting section of the PSA Developer Guide here .
 I'm getting a SQL error that contains a "Foreign Key" or "Column does not belong to table" error message.
 If you hard code the URL to include a ConnectWise PSA version, you must pass the current version on the ConnectWise
PSA environment.
 How do I get added to the API Release notes?
 We post the release notes on our Roadmap page . The form at the top of the page will also subscribe you to email
updates whenever the APIs are updated.
 Does the ConnectWise PSA API mirror the UI?
 We have designed the API to be intuitive for people who have not used ConnectWise PSA before. That means you may see
some slight differences in the way requests are formatted versus the UI. The APIs do use the same business logic when
updating entries.
 How do I see which fields are required?
 When navigating the documentation, flip between the Model and Model Schema views to see the required fields.
 Which REST Client should I use?
 The Postman REST Client is highly recommended and we use it internally for testing.
 I'm getting a 404 error but I can access other endpoints. (I can't access the /Finance/Invoices/ endpoint)
 The ConnectWise PSA version you are on may not include the REST Endpoint you are trying to talk to. Please update your
ConnectWise PSA. The main REST API endpoints were released in waves starting with 2015.3 and conversion from SOAP to
REST was completed with 2016.6. As new endpoints and enhancements are released, they will be in 2016.6+. Check out our
Roadmap for a version guide.
 I'm getting a 404 error but I know the endpoint exists.
 Are you testing against a cloud environment? If you are testing against any cloud environment and you get a 404 error.
Make sure that the CompanyId, Public Key, and Private Key are all correct. You will get that error if your
authentication is wrong. If you switch the codebase from v4_6_release to the ConnectWise PSA version it will show the
authorization error instead. Refer to the Company Info section on how to do this programmatically.
 How do I get a test environment?
 Vendors, please fill out and submit the form found here , and Partners, please send an email to
AccountPSA@ConnectWise.com . In order to expedite your request, please include that you are requesting a test
environment in the summary line.
 Why am I only getting 25 results when doing a GET?
 The default PageSize on requests is 25. Check out the Formatting Requests page and look at the PageSize details.
 How do I add resources to a ticket or other record?
 You can add resources to a record by using the Scheduling API.
 I can't access the university, how can I view the documentation on ConnectWise PSA screens?
 All ConnectWise PSA screens will have a blue question mark in the top right corner. When you click the question mark
you will be directed to the University with guest access to the respective page.
 I'm getting an error regarding deserialization (Cannot deserialize the current JSON array).
 Check to make sure that the call isn't returning a list of objects instead of a single object. For example, the call
GetMembersAsync will return an array of members even if there is only one that can be returned.
 SDK Error: The type or namespace name ConnectWiseDotNetSDK could not be found
 Check to ensure your project is targeting .net 4.5.2 or newer.
 Back to top
 Glossary of Terms
 Change Policy
 Was this article helpful? Yes No Leave feedback Leave feedback How can we improve this article? Yes, you may contact
me about this feedback. Submit feedback
 Recommended articles
 Getting Started Change Policy Roadmap SDK Glossary of Terms
 Article type
 Guide
 Tags
 This page has no tags.
 © Copyright 2026 Developer Network
 Powered by NiCE Knowledge Management
 ®
 Home ConnectWise PSA ConnectWise Automate ConnectWise ScreenConnect ConnectWise CPQ Developer Community FAQ Client ID
© 2026 ConnectWise. All Rights Reserved.

