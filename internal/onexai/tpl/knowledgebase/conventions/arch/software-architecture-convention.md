---
use: architecture
title: Architecture Conventions
short: 'Get Clean Architecture conventions: layered design, dependency rules, testability, and the miniblog reference implementation'
group: Architecture & Design
---



The specification documents have been processed into AI-friendly content

# Software Architecture Convention

Before developing a project, you must design a sound software architecture. A good architecture not only accelerates iteration speed but also reduces the difficulty of understanding and maintaining the codebase. Among various popular architectures in the industry (MVC, Hexagonal, Onion, Clean Architecture, etc.), Clean Architecture is the most widely used in Go project development.

This document covers Clean Architecture in detail, along with the OneX stack's Clean Architecture design and implementation approach.

## Why Software Architecture Matters

Quoting Robert C. Martin from *Clean Architecture*: "The goal of software architecture is to minimize the human resources required to build and maintain the required system."

A sound software architecture delivers these benefits:

- **Testability**: Good architecture improves code testability, strengthening software stability.
- **Maintainability**: Independent, decoupled system components are easier to understand and modify. Structured code organization simplifies maintenance.
- **Extensibility**: The architecture should support system evolution. With proper layering and modularization, features can be extended without full-system refactoring.
- **Reusability**: Common functionality encapsulated as reusable packages/libraries can be shared across projects and modules, improving development efficiency and code quality.

## Clean Architecture Overview

Clean Architecture is a software architecture pattern designed for maintainable, testable, and extensible applications. Originally proposed by Robert C. Martin in his article *The Clean Architecture*, it has been widely adopted in Go project development due to its many advantages.

Architectural forms such as Hexagonal, Onion, Screaming, DCI, and BCE vary in detail but are broadly similar. Their shared goal is **separation of concerns** achieved through layered design, embodying the principles of high cohesion and low coupling.

Applications built with these architectures share five characteristics:

- **Framework Independence**: The architecture does not depend on specific feature-rich libraries. Frameworks become tools rather than constraints.
- **Testability**: Business rules can be tested without a UI, database, web server, or other external elements. Mocking decouples these dependencies in practice.
- **UI Independence**: The UI can be changed without altering the rest of the system. For example, a web UI can be replaced with a console UI without touching business rules.
- **Database Independence**: You can swap MariaDB for Mongo, Oracle, Etcd, or another database. Business rules are not bound to any specific database.
- **External Agency Independence**: In principle, business rules can operate without any knowledge of the outside world.

These five characteristics can also be viewed as five constraints. Any architecture that satisfies them qualifies as a Clean Architecture implementation. In common usage, "Clean Architecture" typically refers to the Onion Architecture.

> **Note**: Robert C. Martin wrote an entire book on Clean Architecture — *Clean Architecture: A Craftsman's Guide to Software Structure and Design* — for those seeking deeper knowledge.

## OneX Stack Clean Architecture Implementation

Any architecture satisfying the five Clean Architecture constraints qualifies. The OneX stack has designed its own Clean Architecture implementation, inspired by industry practice. Its key differentiator: **simpler and more practical**, omitting some layering while retaining only the essential layers, yielding greater readability and maintainability.

### Three-Tier Architecture Diagram

```yaml
Architecture_Name: Clean Three-Tier Software Architecture
Design_Principles:
  - Top-down single-direction dependency (Handler -> Biz -> Store)
  - Interface decoupling (IBiz, IStore) for testability and extensibility
  - Separation of concerns across layers

Layers:
  1_Handler_Layer:
    Role: API request parsing, validation, dispatch, and response
    Components:
      - Default: Assign default values to request parameters
      - Validation: Validate request parameter legality by calling IBiz interface to trigger validation logic
      - Handler: Main logic dispatch and response return
    Dependencies:
      Calls: IBiz interface (Biz layer)

  2_Biz_Layer:
    Role: Concrete business logic implementation, organized by REST resource, supports cross-module calls
    Components:
      - Biz: Core business logic, implements IBiz interface
      - Conversion: Struct type conversion, data structure mapping, calls IStore interface
    Dependencies:
      Implements: IBiz interface
      Calls: IStore interface (Store layer)

  3_Store_Layer:
    Role: Data persistence and external service interaction (DB / third-party microservices), CRUD operations
    Components:
      - Generic Store: Universal storage layer providing base CRUD methods inherited by upper resources
      - CronJob: Scheduled task component
      - Job: Async task component
      - Other: Extended storage components
    Dependencies:
      Implements: IStore interface
```

The architecture has three layers:

- **Handler Layer (handler/resource layer)**: Handles API request parameter parsing, validation, business logic dispatch, and response construction. Contains `Default` and `Validation` sub-modules for setting default parameter values and validating request legality.

- **Biz Layer (business/logic layer)**: Contains the concrete business logic implementation. Organized into modules by REST resource type, with cross-module calls allowed internally. Also includes a `Conversion` module for struct type conversion.

- **Store Layer (data access/infrastructure layer)**: Interacts with databases and third-party microservices to perform CRUD operations. Abstracts a Generic Store layer — REST resource data operations above it can inherit Generic Store methods rather than re-implementing them.

Key characteristics of this architecture:

- Clear layered structure with well-defined responsibilities per layer.
- Interface-based decoupling between layers, enabling testability, independence, and extensibility.
- Unidirectional, single-layer dependency from top to bottom (arrows in diagrams represent the dependency direction), providing clear dependency relationships that make code easier to understand and maintain.

The three layers shown are not a hard limit — layers can be added or removed as needed. However, **the dependency direction is fixed: always unidirectional from top to bottom**.

### Request Execution Flow

```yaml
Execution_Flow_Architecture:
  Title: API Request Processing Execution Path
  Description: The unidirectional call chain from API initiation through Generic Store persistence.

  Layers:
    1_Handler_Layer:
      Layer_Name: Handler Layer
      Role: Request entry and pre-processing
      Internal_Flow:
        - Component: API
          Step: 0
          Action: Initiate HTTP / RPC interface request
        - Component: Default
          Step: 1
          Action: Populate default values for request parameters
        - Component: Validation
          Step: 2
          Action: Validate request parameter legality
        - Component: Handler Method
          Step: 3
          Action: Dispatch the request, prepare to pass downstream
      Outbound_Call: Handler Method -> calls Biz Layer Biz method

    2_Biz_Layer:
      Layer_Name: Biz Layer
      Role: Business logic processing and type conversion
      Internal_Flow:
        - Component: Biz Method
          Step: 4
          Action: Execute concrete business logic operations
        - Component: Conversion
          Step: 5
          Action: Perform data struct type conversion (e.g., DTO/DO mapping)
      Outbound_Call: Conversion -> calls Store Layer Store method

    3_Store_Layer:
      Layer_Name: Store Layer
      Role: Data persistence and low-level storage operations
      Internal_Flow:
        - Component: Store Method
          Step: 6
          Action: Execute REST resource-specific data storage logic
        - Component: Generic Store
          Step: 7
          Action: Inherit and call universal low-level CRUD storage methods

  Sequential_Execution_Chain:
    - "API"
    - "Handler Layer -> Default"
    - "Handler Layer -> Validation"
    - "Handler Layer -> Handler Method"
    - "Biz Layer -> Biz Method"
    - "Biz Layer -> Conversion"
    - "Store Layer -> Store Method"
    - "Store Layer -> Generic Store"
```

When a request arrives, it passes through the `Default` module (setting default parameter values), then the `Validation` module (validating parameter legality). Once validated, the Handler method processes the request and forwards it to the Biz layer's Biz method. In the Biz method, data type conversion occurs — the Biz layer data structures are converted to Store layer data structures. Store layer methods, which inherit from Generic Store, ultimately perform the CRUD operations.

### Dependency Rules

The key to making Clean Architecture work is the **dependency rule**: code dependencies must flow from top to bottom, unidirectionally. This applies to code names, functions/methods, variables, and all other software entities. **Lower layers must never be aware of any objects in upper layers.** Data formats declared in an upper layer must not be used by a lower layer.

Beyond layer-to-layer package dependencies, each layer may import other Go packages (internal, external, framework, etc.). However, circular dependencies must be avoided.

```yaml
Architecture_Dependency_Rules:
  Title: Code Dependency Relations
  Description: Unidirectional code dependency rules across layers and shared infrastructure (PKG).

  Dependency_Notation_Rule:
    Notation: "A <- B"
    Meaning: "A depends on B"
    Explanation: "Arrow points to the depended-upon party (downstream/lower component)"

  Layer_Dependencies:
    1_Handler_Layer:
      Layer_Name: Handler Layer
      Depends_On:
        - Target: Biz Layer
          Type: Direct business dependency
          Description: Handler depends on business logic interfaces provided by Biz
        - Target: PKG (internal packages, external packages, framework packages, etc.)
          Type: Infrastructure dependency
          Description: Handler depends on common utilities and framework packages

    2_Biz_Layer:
      Layer_Name: Biz Layer
      Depends_On:
        - Target: Store Layer
          Type: Direct business dependency
          Description: Biz depends on data access interfaces provided by Store
        - Target: PKG (internal packages, external packages, framework packages, etc.)
          Type: Infrastructure dependency
          Description: Biz depends on common utilities and framework packages

    3_Store_Layer:
      Layer_Name: Store Layer
      Depends_On:
        - Target: PKG (internal packages, external packages, framework packages, etc.)
          Type: Infrastructure dependency
          Description: Store depends on common utilities and framework packages

    4_PKG_Infrastructure:
      Layer_Name: PKG (internal packages, external packages, framework packages, etc.)
      Role: Global shared infrastructure layer
      Depends_On: []  # No upward business dependencies
      Description: Contains common internal utility packages, third-party external packages, and framework packages. All upper business modules depend on it unidirectionally.

  Dependency_Chain_Summary:
    Top_Down_Chain: "Handler Layer -> depends on -> Biz Layer -> depends on -> Store Layer"
    Global_Shared_Dependency: "Handler / Biz / Store Layers -> all unidirectionally depend on -> PKG"
```

### Layer Design Details

The OneX stack Clean Architecture has three layers: Store, Biz, and Handler. Each carries different responsibilities.

#### Store Layer (Storage/Infrastructure/Frameworks-and-Drivers)

The Store layer is responsible for interacting with databases and external services, serving as the application's data engine for input and output. **Critically, the Store layer only performs CRUD operations against databases or external services — it encapsulates no business logic.**

The Store layer also handles data conversion: transforming data from databases/microservices into structures recognizable by the Handler and Biz layers, and vice versa.

#### Biz Layer (Business/Usecases)

The Biz (Business) layer is the application layer of the domain model, responsible for coordinating interactions between entities and value objects to fulfill specific business requirements. The Biz layer is affected by business logic changes, but is not affected by other layers (such as UI and database).

```yaml
Data_Flow_Architecture:
  Title: Data Flow and Call-Return Loop
  Description: Complete flow from Handler-initiated calls through Biz and Store layers, CRUD interaction with external systems, and data return along the original path.

  Notation_Rule:
    Arrow_Meaning: "Data flow and control flow direction"

  Layers_And_Flows:
    1_Handler_Layer:
      Layer_Name: Handler Layer
      Role: Interface access and request dispatch
      Data_Flow:
        - Direction: Outbound (downward)
          Target: Biz Layer
          Action: Call
          Description: Pass parsed and validated request data to Biz Layer
        - Direction: Inbound (upward)
          Source: Biz Layer
          Action: Return
          Description: Receive processed data from Biz Layer and package response for client

    2_Biz_Layer:
      Layer_Name: Biz Layer
      Role: Core business logic and data processing
      Internal_Processing:
        - Module: Business Logic Processing
          Role: Execute core business rules, state machines, and workflows
        - Module: Data Processing
          Role: Perform data cleaning, assembly, and format conversion
      Data_Flow:
        - Direction: Outbound (downward)
          Target: Store Layer
          Action: Call
          Description: Initiate low-level data persistence or query requests
        - Direction: Outbound (upward)
          Target: Handler Layer
          Action: Return
          Description: Return final processed business results upward to Handler Layer
        - Direction: Inbound (upward)
          Source: Store Layer
          Action: Receive Return
          Description: Receive data persistence/query results from Store Layer

    3_Store_Layer:
      Layer_Name: Store Layer
      Role: Data access and external system integration
      External_Operations:
        - Target_System: Database
          Operation_Type: CRUD (Create, Read, Update, Delete)
          Description: Execute local/distributed database data read/write
        - Target_System: Microservices
          Operation_Type: CRUD (remote calls / data interaction)
          Description: RPC/HTTP data interaction with third-party microservices
      Data_Flow:
        - Direction: Outbound (upward)
          Target: Biz Layer
          Action: Return
          Description: Return raw data from database/microservices upward to Biz Layer

  Complete_Data_Loop_Summary:
    Downstream_Call_Chain (Request Path):
      - "Handler Layer --(call)--> Biz Layer [Business Logic + Data Processing] --(call)--> Store Layer --(CRUD)--> Database / Microservices"
    Upstream_Return_Chain (Response Path):
      - "Database / Microservices --(result data)--> Store Layer --(return)--> Biz Layer --(return)--> Handler Layer"
```

In real enterprise application development, the Biz layer is the most frequently changed layer.

#### Handler Layer (Controller/Service)

The Handler layer receives HTTP/RPC requests and performs parameter parsing, validation, business logic processing, and response construction. Its core purpose is to transform user input into domain model operations and return results. This layer also includes adapters for converting data from external forms (e.g., external services) into internal forms usable by the Biz layer.

The Handler layer forwards requests to the Biz layer, receives processed results, repackages them, and returns them to the caller. The Handler layer acts as a business router.

```yaml
Handler_Biz_Dispatcher_Architecture:
  Title: Handler Layer Parameter Processing, Business Dispatch, and Biz Layer Resource Operations
  Description: Detailed Handler layer processing steps after receiving an API request (parse, validate, dispatch), and how requests are routed to specific Biz layer REST resource operation modules (create, query, delete, etc.).

  API_Interaction:
    Entry_Point: API Request
    Request_Flow: "Request -> enters Handler Layer [Parameter Parsing]"
    Response_Flow: "Response <- returned from Handler Layer [Parameter Parsing] to client"

  Layers_And_Components:
    1_Handler_Layer:
      Layer_Name: Handler Layer
      Role: API request pre-processing, validation, dispatch, and response
      Internal_Pipeline:
        - Step_1:
            Name: Parameter Parsing
            Role: Parse HTTP/RPC request body, query parameters, and headers; convert to internal structs. Also serves as the response egress point.
        - Step_2:
            Name: Parameter Validation
            Role: Check parameter legality (required field checks, regex matching, numeric range validation)
      Dispatch_Action:
        Name: Business Dispatch
        Role: After validation passes, dispatch the request to the corresponding Biz layer logic method based on request route and resource action

    2_Biz_Layer:
      Layer_Name: Biz Layer
      Role: Execute core business logic for the corresponding REST resource
      Resource_Action_Modules:
        - Module: Resource Creation
        - Module: Resource Query
        - Module: Resource Deletion
        - Module: ... (Other resource operations: update, batch processing, etc.)

  Sequential_Execution_Chain:
    - Step_1: "[API Request] Initiate HTTP/RPC request"
    - Step_2: "[Handler Layer -> Parameter Parsing] Extract and convert request parameters"
    - Step_3: "[Handler Layer -> Parameter Validation] Verify parameter legality"
    - Step_4: "[Handler Layer -> Business Dispatch] Route dispatch by Resource/Action"
    - Step_5: "[Biz Layer] Execute matching resource method (Create | Query | Delete | ...)"
    - Step_6: "[Handler Layer -> Parameter Parsing] Receive Biz Layer processing result, package and return to [API Request]"
```

> **Note**: In MVC architecture, the handler layer is typically called "Controller"; in gRPC services, it is called "Service". The OneX stack standardizes on "Handler" for consistency. Most Go projects — including prominent open-source projects like Kubernetes, Gin, and Echo — name the request-processing layer "Handler" rather than "Controller" or other names. "Handler" accurately conveys the responsibility of handling requests.

### Interface Dependency Patterns

In Clean Architecture design, layers are decoupled through interfaces to reduce dependencies and enhance extensibility. There are two interface dependency patterns:

- **Pattern 1 (Consumer-Defined Interface / Dependency Inversion)**: The outer component declares the capabilities it needs; the inner component implements those capabilities.
- **Pattern 2 (Provider-Defined Interface / Service-Oriented)**: The inner component first provides the required capabilities (interfaces); the outer component can then call those capabilities. The outer component's capabilities depend on the inner component's capabilities.

```yaml
Interface_Dependency_Patterns:
  Title: Two Interface Dependency Patterns Compared
  Description: Contrast between "consumer-defined" (dependency inversion) and "provider-defined" (service-oriented) architectural decoupling patterns.

  Patterns:
    Pattern_1:
      Pattern_Name: Pattern 1 — Consumer-Defined Interface (Dependency Inversion / DIP)
      Core_Concept: Interfaces are defined by the "caller/upper layer" and implemented by the "implementer/lower layer". Aligns with Go's recommended "implicit interfaces" and the Dependency Inversion Principle (DIP).
      Interface_Ownership:
        - Layer: Handler Layer
          Owns_Interface: IBiz (defines the business interface Handler itself needs)
        - Layer: Biz Layer
          Owns_Interface: IStore (defines the data storage interface Biz itself needs)
      Implementation_Relationships:
        - Store Layer --[implements (dashed arrow)]--> IStore in Biz Layer
        - Biz Layer   --[implements (dashed arrow)]--> IBiz in Handler Layer
      Characteristics:
        - Arrow type: Dashed arrow (represents "implements" relationship)
        - Advantages: Upper layer fully controls interface specification; lower-layer changes do not affect upper layer; excellent for Mock-based unit testing

    Pattern_2:
      Pattern_Name: Pattern 2 — Provider-Defined Interface (Service-Oriented)
      Core_Concept: Interfaces are directly exposed and defined by the "implementer/lower layer"; the upper layer calls the exposed interfaces. Resembles traditional Java / RPC service definition patterns.
      Interface_Ownership:
        - Layer: Biz Layer
          Owns_Interface: IBiz (exposes its own business capabilities externally)
        - Layer: Store Layer
          Owns_Interface: IStore (exposes its own data access capabilities externally)
      Call_Relationships:
        - Handler Layer --[calls (solid arrow)]--> IBiz in Biz Layer
        - Biz Layer     --[calls (solid arrow)]--> IStore in Store Layer
      Characteristics:
        - Arrow type: Solid arrow (represents "direct call/dependency" relationship)
        - Advantages: Interface belongs to the service provider; structure is simple and intuitive; aligns with traditional API/SDK development habits

  Pattern_Comparison_Summary:
    Pattern_1_Use_Case: "Recommended for Go projects, projects requiring rigorous unit testing, and strict Clean Architecture projects"
    Pattern_2_Use_Case: "Recommended for traditional Java/Spring projects, microservice SDK exports, or simple layered architecture projects"
```

In Pattern 1, the import relationship is **inner imports outer**. In Pattern 2, the import relationship is **outer imports inner**.

The OneX stack adopts **Pattern 2**: develop inner components first, then outer components. The concrete development order is: Store layer first, then Biz layer, then Handler layer last.

### Inter-Layer Communication

The Handler, Biz, and Store layers communicate exclusively through interfaces. This approach:

1. Supports **different implementations** for the same functionality (plugin capability).
2. **Decouples** the concrete implementations of each layer, making each layer independent and testable.

```yaml
Interface_Driven_Architecture:
  Title: Interface-Driven Layered Decoupled Architecture
  Description: Classic "programming to interfaces" pattern. Upper layers (callers) depend only on interface contracts; lower layers (implementers) provide the implementation, achieving compile-time decoupling and runtime polymorphic calls.

  Components_And_Relationships:
    1_Entry_Point:
      Component: API
      Type: Request Entry Point
      Flow: "API --(request)--> Handler Layer"

    2_Handler_Layer:
      Component: Handler Layer
      Role: Presentation / Interface Access Layer
      Relationships:
        - Target: IBiz Interface
          Relation_Type: Invoke / Call
          Description: Handler holds an IBiz interface handle and only initiates business calls through the interface
        - Target: Biz Layer
          Relation_Type: Runtime Data Flow
          Description: At runtime, the underlying reference actually points to Biz Layer's concrete implementation

    3_IBiz_Interface:
      Component: IBiz Interface
      Type: Business Logic Interface Contract
      Role: Isolates Handler Layer from Biz Layer's concrete business implementation

    4_Biz_Layer:
      Component: Biz Layer
      Role: Core Business Logic Implementation Layer
      Relationships:
        - Target: IBiz Interface
          Relation_Type: Implement
          Description: Biz Layer provides the concrete implementation of the IBiz interface
        - Target: IStore Interface
          Relation_Type: Invoke / Call
          Description: Biz Layer holds an IStore interface handle and initiates storage calls through the interface
        - Target: Store Layer
          Relation_Type: Runtime Data Flow
          Description: At runtime, the underlying reference actually points to Store Layer's concrete persistence implementation

    5_IStore_Interface:
      Component: IStore Interface
      Type: Data Storage Interface Contract
      Role: Isolates Biz Layer from Store Layer's concrete database/storage implementation

    6_Store_Layer:
      Component: Store Layer
      Role: Data Persistence Implementation Layer
      Relationships:
        - Target: IStore Interface
          Relation_Type: Implement
          Description: Store Layer provides the concrete implementation of the IStore interface (database/ORM/microservice calls)

  Architecture_Summary:
    Static_Contract_Chain:
      - "Handler Layer --[calls]--> IBiz Interface <--[implements]-- Biz Layer"
      - "Biz Layer --[calls]--> IStore Interface <--[implements]-- Store Layer"
    Runtime_Execution_Chain:
      - "API -> Handler Layer -> Biz Layer -> Store Layer"
```

## How to Test Clean Architecture

Each layer communicates through interfaces, which makes every layer independently testable.

### Store Layer Testing

The Store layer depends on databases and possibly third-party microservices. Use:
- `sqlmock` to simulate database connections.
- `httpmock` to simulate HTTP requests.

### Biz Layer Testing

The Biz layer depends on the Store layer. Use `golang/mock` to mock the Store layer for testing. Example:

```go
func Test_postBiz_Delete(t *testing.T) {
    // Create a new gomock controller to manage Mock objects
    ctrl := gomock.NewController(t)
    defer ctrl.Finish() // Ensure Finish is called at test end to verify all expected calls

    // Construct Mock PostStore
    mockPostStore := store.NewMockPostStore(ctrl)
    // Set expectation for Delete method: called once in context, with any argument, returning nil (no error)
    mockPostStore.EXPECT().Delete(context.Background(), gomock.Any()).Return(nil).Times(1)

    // Construct Mock IStore
    mockStore := store.NewMockIStore(ctrl)
    // Set expectation for Posts method: can be called any number of times, returns mockPostStore
    mockStore.EXPECT().Posts().AnyTimes().Return(mockPostStore)

    // Initialize postBiz instance with Mock IStore
    biz := &postBiz{store: mockStore}

    // Execute Delete method with context and an empty DeletePostRequest
    got, err := biz.Delete(context.Background(), &apiv1.DeletePostRequest{})

    // Assert the returned result matches the expected DeletePostResponse
    assert.Equal(t, &apiv1.DeletePostResponse{}, got, "Expected response does not match")
    // Assert err is nil, ensuring no error occurred
    assert.Nil(t, err, "Expected no error, but got one")
}
```

The above code uses `golang/mock`-generated Store layer Mock methods `NewMockPostStore` and `NewMockIStore`.

### Handler Layer Testing

The Handler layer depends on the Biz layer. Similarly, use `golang/mock` to mock the Biz layer. Refer to the test case `TestHandler_DeletePost` for an example.
